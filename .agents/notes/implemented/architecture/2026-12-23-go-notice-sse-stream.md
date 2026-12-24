# Agent Note: Go 通知实时流采用 SSE 与 Redis 跨实例分发

Status: implemented

## Problem

前端通知组件通过 HTTP SSE 接收实时通知，不依赖 WebSocket/STOMP；Django 生产镜像运行 WSGI，不注册实时流路由；Go 后端在现有 HTTP/Redis/PostgreSQL 基础上提供实时通知，并同时处理以下安全与一致性边界：

- 浏览器连接不能把访问令牌放进查询参数，令牌失效、登出、改密或禁用后长连接必须尽快断开。
- 通知推送不能泄露正文、目标用户和发布人等后台敏感字段。
- 多实例部署时，任意实例完成发布或撤回后，所有实例上的目标用户都应收到事件；重复发布、撤回和事务回滚不得产生假事件。
- 前端需要在 Go 与 Django 之间切换；Django 没有实时流时应静默降级为快照拉取，不能破坏登录和通知列表。
- 每个用户不能无限占用长连接，慢客户端不能拖垮服务端事件分发。

该决策补充 [Go 替代后端架构蓝图](./2026-12-14-go-backend-architecture-and-fastapi-replacement.md) 中的通知模块运行边界。

## Decision

Go 后端新增仅 Go 注册的 `GET /api/v1/system/notices/stream` SSE 端点，前端通知组件改用它接收实时通知；Django 保持现有接口，不新增该路由。

### 服务端流与认证边界

- 路由只挂 `auth.RequireAuth`，不套审计中间件；只接受 `Authorization: Bearer <accessToken>` 请求头，`?token=` 查询参数不参与认证并返回 `401`。
- 成功响应为 `200 text/event-stream; charset=utf-8`，设置 `Cache-Control: no-cache, no-transform` 与 `X-Accel-Buffering: no`；连接建立后先发送 `: connected`，心跳发送注释 `: ping`。
- 事件类型固定为 `notice.published`、`notice.revoked` 和 `stream.closed`。发布事件只含 `id/title/type/publishTime`，撤回只含 `id`，认证终止只含 `{"reason":"auth_invalid"}`，正文、目标用户和发布人不进入 SSE。
- 每用户每实例最多 5 条连接，第 6 条返回 `429`；每条连接使用容量 16 的非阻塞缓冲，缓冲满时主动关闭并注销慢客户端。
- 心跳周期调用认证器复核令牌；令牌过期、撤销、用户禁用、登出或改密后发送 `stream.closed` 并断开连接。服务关闭时先关闭 hub 再等待订阅 goroutine 退出，使长连接及时结束。

### 事件触发与跨实例分发

- `NoticeEventSink` 只在 `PublishNotice` / `RevokeNotice` 真正改变状态且事务提交成功后触发；幂等重复请求和事务回滚不发送事件。
- 本实例先向本地 hub 分发，再向 Redis 频道 `dvadmin:notice-events:v1` 发布最小消息 `{"source","kind","noticeId"}`；Redis 发布失败只记录 `slog.Warn`，不阻塞本地送达。
- 订阅端跳过与自身 `source` 相同的消息，跨实例消息按 `noticeId` 回查 PostgreSQL，只向 `target_type=1` 的全体用户或 `target_type=2` 的目标用户分发；不把完整通知载荷复制进 Redis。
- `go-redis` 的 `Subscribe` 自带重连，订阅 goroutine 绑定可取消的 `context.Context`，不另建无界重连循环。

### 前端接入与降级

- `frontend/src/composables/notice/useNoticeStream.ts` 使用 `fetch` 携带 Bearer 头与 `Accept: text/event-stream`，通过 `ReadableStream` 增量解析 SSE，处理分块拆行、CRLF/CR/LF、多行 `data` 并忽略注释行。
- `404/405/406/501` 视为后端不支持实时流（Django DRF 详情路由内容协商可能返回 `406`），静默停止且不提示、不重连；`401` 或 `stream.closed/auth_invalid` 时比较建连令牌与 `AuthStorage.getAccessToken()`，令牌已更新则最多重建一次，否则终止。
- 网络错误、意外断流和 `429` 采用指数退避，最多重试 3 次；重连成功调用快照刷新回调，重试耗尽再刷新一次快照并停止。
- 通知组件按 ID 去重插入并只弹窗一次，撤回按 ID 移除；挂载快照与实时推送并发时按 ID 合并并保留推送新增，同时用 `listVersion` 防止已读操作被旧快照覆盖。组件卸载时停止流并注销实例，`cleanupRealtimeConnections()` 在登出或会话重置时中断连接。

### 契约与部署

- `go-backend/openapi.yaml`、路由注册表和根契约脚本登记 `notices_stream` 能力键；Django 侧以 capability 声明该路由缺席，而不是伪造兼容端点。
- `deploy/nginx/nginx.conf.template` 在 `location /api/` 之前提供精确 SSE location，关闭代理缓冲与缓存并放宽读取超时，避免事件被 Nginx 聚合或缓存；模板不包含 `/ws/` 代理或 WebSocket upgrade 映射。

## Verification

- Go 单元测试覆盖 Bearer 认证、响应头、全体/定向隔离、最小载荷、幂等与回滚不触发、第 6 连接 `429`、慢客户端断开、心跳复核、hub 关闭、Redis 同 source 跳过与失败告警。
- Go 双实例 PostgreSQL 16/Redis 集成测试覆盖跨实例发布/撤回、目标隔离、回滚无推送以及登出/改密/禁用后连接关闭。
- 前端单测覆盖分块/多行解析、去重、撤回、快照并发合并、静默降级、令牌重建、指数退避、卸载和 `cleanupRealtimeConnections()` 中断。

## Alternatives considered

### 继续使用 STOMP/WebSocket 推送通知

最强论据：全双工 STOMP 连接便于未来扩展客户端上行消息，在线用户统计和通知可以共用一套连接。

否决理由：通知场景是纯服务端到客户端的单向推送，引入 STOMP 需要维护 broker/订阅协议和 WebSocket 升级链路；Django 生产镜像使用 WSGI，Channels/WebSocket 不在部署范围内，而 Go 侧需要额外实现 STOMP 帧语义才能与前端兼容。通知拆为 HTTP SSE 可以复用现有鉴权与 Nginx 基础设施，并避免扩大 WebSocket 暴露面；前端只保留随登出/会话重置断开的 SSE 实时流注册表，WebSocket/STOMP 与在线人数链路不在仓库中保留。

### 只通过 Redis 发布事件，不在本地先分发

最强论据：所有实例统一走 Redis Pub/Sub 可以保持单一路径，避免本地分发与跨实例分发两套逻辑。

否决理由：发布实例的本地客户端需要等待一次 Redis 往返，Redis 短暂不可用时连本机用户也会收不到通知。先在本地 hub 分发再尽力发布 Redis，可以让 Redis 故障只影响跨实例扩散，并在日志中显式告警。

### 在推送载荷中携带完整通知内容与目标用户

最强论据：前端收到事件后可以直接渲染详情，减少一次快照或详情请求。

否决理由：通知正文、目标用户和发布人受字段权限与数据范围控制，长连接推送会把敏感字段扩散到浏览器内存和代理日志之外的通道；只推送最小元数据，由前端按既有 `my-page` 权限接口刷新快照，能保持原有脱敏与范围过滤边界。

### 同时为 Django 实现 SSE 端点保持双后端实时能力

最强论据：前端无需区分后端，切换 Django 时也能实时收到通知。

否决理由：Django 当前生产部署是 WSGI，新增长连接需要独立 worker、连接治理和跨进程分发方案，超出本次 Go 通知能力范围。前端把 `404/405/406/501` 作为明确的不支持信号静默降级，先保证双后端切换不报错。

## Consequences

- 收益：Go 通知实时流只依赖现有 HTTP/Redis/PostgreSQL，具备明确认证复核、目标过滤、最小载荷和多实例分发边界；Nginx 与契约测试把流式响应要求固定下来，前端在 Django 下仍可正常工作。
- 代价：Redis Pub/Sub 是尽力而为通道，发布失败或订阅短暂中断时不会重放历史事件，客户端必须依赖重连后的快照刷新收敛；心跳复核会增加周期性认证查询；Django 下没有实时推送，只保留挂载/重连快照刷新。
- 运维约束：Nginx 必须保留精确 SSE location 的关闭缓冲、关闭缓存和读取超时设置；反向代理若替换为其他组件，需要保持同等流式转发行为。
