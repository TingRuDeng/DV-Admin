# Agent Note: 引入 Go 替代后端替换 FastAPI 的重构架构蓝图

Status: implemented

## Problem

本仓同时维护 `backend/`（Django 5.2 + DRF）与 `fastapi/`（FastAPI + Tortoise ORM）两套面向同一前端的替代后端。核心域已经收敛为 4 个模块（`oauth`、`system`、`information`、`files`），数据面是 8 张业务表（`system_users`、`system_roles`、`system_permissions`、`system_departments`、`system_notices`、`system_notice_reads`、`system_operation_log`、`oauth_oidc_identities`）加 3 张多对多表（`system_users_to_system_roles`、`system_roles_to_system_permissions`、`system_roles_to_system_departments`）。规模不大，但安全与一致性不变量密集：

- 角色 `data_scope` 有 5 级语义（全部、本人、本部门、本部门及下级、自定义部门），用户、日志、通知管理的查询都必须套用同一套范围过滤。
- 角色与权限的授予在事务内经过 `GrantBoundary` 行锁校验，委派管理员只能授出自己权限的子集，写入时先锁操作者再锁目标。
- 用户敏感字段按字段级权限脱敏，读取与写入分别受 `system:users:field:plain`、`system:users:field:write` 控制。
- 新密码策略为 15–128 个字符，带常见密码拒绝列表；存储使用 `pbkdf2_sha256`（600,000 轮），验密接受 `pbkdf2_sha256` 与 OIDC 开通账号的 `"!"` 禁用前缀，不接受 `bcrypt`。
- 生产配置启动即校验，弱密钥、缺失依赖或危险默认值必须 fail-closed。
- OIDC 走授权码 + PKCE（S256），校验 JWKS、`state`、`nonce` 与签名算法白名单。
- 登录限流与令牌撤销依赖 Redis 原子操作；登录限流不可用时返回 503，生产令牌撤销不允许内存后备。

在这些不变量之上，向 Go 切换还受四重硬约束：

1. 下游 `JAsset-Admin` 仍把本仓 `backend/` 与 `frontend/` 当作上游基线，不能直接移除 Django。Go 后端必须先证明自己能独立承接契约，Django 才有退场讨论空间。
2. 同仓长期维护三套后端（Django + FastAPI + Go）的成本不可持续：迁移期间可以短暂三套并存，但必须有明确的 FastAPI 退场门禁，不能把“再加一套”变成常态。
3. 现有 Vue 3 前端有 444 个源文件、110 个单测文件与 450 个 vitest 测试条目（`pnpm exec vitest list`）、15 个 Playwright spec，并已对齐 FastAPI 口径的 54 个关键端点契约。同步重做前端会丢掉这套现成的端到端验收标尺，把后端迁移变成前后端双重迁移。
4. 仓库根目录 `LICENSE` 是 GPL-2.0，而 `backend/LICENSE` 与 `frontend/LICENSE` 是 MIT；Django 登出只把 Refresh Token 加入黑名单，Access Token 在过期前仍可使用，FastAPI 则会在登出时立即拉黑 Access Token，两者存在安全语义漂移；一旦 Go 加入，`oidc_policy.py` 的跨语言逐字节比对也无法继续作为防漂移手段。

## Decision

DV-Admin 当前采用 `frontend/` 加 `Django + Go` 两套替代后端的长期形态：`backend/` 服务下游基线，`go-backend/` 承接共享契约与新的部署主线，`fastapi/` 已移除。以下为已落地并持续生效的架构决策。

### 1. 保留 Vue 3 前端与共享业务契约

当前保留 Vue 3 前端和已有业务契约，包括 Django 的 `{code, msg, errors, data}` 与 Go 的 `{code, message, data}` 响应信封、`{list, total}` 分页和驼峰 JSON。Go 以原生方式实现同一业务域，继续用现有 Vue 页面、契约测试与 Playwright 真实后端烟测验收。Go 领域层与 Vue 路由展示适配保持解耦：领域服务不返回 Vue 组件路径或菜单展示结构，路由适配放在独立边界内。React 前端仍是后续可选演进，不进入当前后端架构的关键路径。

### 2. 留在 `DV-Admin` 仓内，长期 `Django + Go`

`go-backend/` 位于当前仓库内，并与 `backend/`、`frontend/` 同批演进契约和测试。当前仓库长期形态为 `Django + Go` 双后端，Django 服务下游基线，Go 承接新的契约与部署主线；`fastapi/` 目录已删除。

根目录 `LICENSE` 已收口为标准 MIT（`Copyright (c) 2019-present TingRuDeng`，尾部指向 `THIRD_PARTY_NOTICES`）；`frontend/LICENSE` 包含 vue3-element-admin 两条上游 MIT 版权行（PanJiaChen、有来开源组织），`backend/LICENSE` 保持原文不变。根 `THIRD_PARTY_NOTICES` 记录 vue3-element-admin、SecLists 密码清单（Django 与 Go 两份打包副本逐字节一致并附 SHA-256 核验）与 Geist/Geist Mono 字体（SIL OFL-1.1）。

### 3. 全环境 PostgreSQL 16，沿用干净表结构与 Django 兼容密码

Go 的开发、测试、生产统一使用 PostgreSQL 16，对齐 `deploy/compose.production.yml` 的 `postgres:16-alpine`。Go 不维护 SQLite/MySQL 方言，也不为本地便利引入第二套数据库行为。表结构沿用干净的 `system_*`、`oauth_*` 与三张多对多表，保留 `created_at`/`updated_at`，不背 Django `AbstractUser` 与 `token_blacklist` 的遗留列。

密码处理与 Django 兼容：新密码写入使用 `pbkdf2_sha256`、600,000 轮、22 字符盐；验密接受 `pbkdf2_sha256` 与以 `"!"` 开头的禁用密码，不接受 bcrypt 哈希。新密码在写入前统一执行 15–128 字符长度校验与常见密码拒绝列表。

### 4. Go 技术栈与实用型模块化单体

Go 后端技术栈：

- HTTP：`chi` + 标准库 `net/http`
- 数据库：`pgx/v5` + `sqlc` + `goose`
- Redis：`go-redis/v9`
- 日志：标准库 `slog`
- JWT：`golang-jwt/jwt/v5`
- OIDC：`go-jose/v4` 负责 JOSE/JWK/JWT 校验，标准库 `net/http` 负责 discovery、JWKS 与令牌端点请求
- Excel：`excelize`
- 拼音：`go-pinyin`
- OpenAPI 契约测试：`gopkg.in/yaml.v3`
- 静态检查：`golangci-lint`

采用实用型模块化单体与显式构造函数装配，不引入 Wire、Fx 或重型 DDD 分层。模块边界按业务域切分，依赖通过构造函数参数显式传入，装配入口集中在 `cmd/server/`，避免隐式依赖图和运行期反射。

### 5. 单份权威 OpenAPI 契约与双向路由清单

`go-backend/openapi.yaml` 是 Go 侧唯一权威 OpenAPI 3.0.3 契约文件。仓库不提供内嵌 Swagger/ReDoc 页面；契约变更先改 `openapi.yaml`，再改处理器与测试，处理器不成为事实上的唯一契约来源。

双向清单测试位于 `go-backend/cmd/server/openapi_routes_test.go`，基于 `gopkg.in/yaml.v3`、`httpapi.RouteRegistry` 与 `chi.Walk`：真实 chi 路由、注册元数据、`openapi.yaml`、54 个关键端点契约与 `scripts/api_runtime_route_contracts.py` 互相核对，未注册、删除、重复或方法漂移都会失败。

当前路由与前端视图清单不包含 Swagger/ReDoc、内嵌平台文档页或旧兼容入口（如 `/api/v1/oauth/home/`、部门/菜单/角色旧查询别名、用户 PATCH 与默认密码 POST 重置）；Django 与 Go 均只暴露共享契约与登记在案的兼容路由。

### 6. 跨后端安全拉齐与 Golden JSON 防漂移

Django 与 Go 在当前实现中拉齐了登出语义：登出立即撤销当前 Access Token 并写入 Redis 黑名单，同时消费提交的 Refresh Token；Django 默认认证类为 `RevocableJWTAuthentication`，登出在解析刷新令牌前写入 `dvadmin:access:revoked:{jti}`，存储故障返回 503 而不降级 LocMem。Go 生产环境的令牌撤销与登录限流 fail-closed，不允许静默降级。

跨语言 OIDC 协议决策由 `tests/fixtures/oidc_policy_golden.json` 的 130 条向量冻结，覆盖 discovery 文档校验、PKCE challenge、`state`/`nonce`、签名算法白名单、issuer/audience 校验与错误分支。同一份 JSON 由 Django `pytest`（`backend/drf_admin/apps/oauth/test_oidc_policy_golden.py`）与 Go `go test`（`go-backend/internal/modules/oauth/oidc_policy_golden_test.go`）同跑；`tests/test_oidc_policy_contract.py` 校验双方入口与 Go 测试通过。向量只保存公开 JWK 与预签名 JWT，私钥不落盘。新增 OIDC 决策先加向量，再改实现。

### 7. 已交付的端到端能力

- 许可证与第三方声明收口、Django/Go 登出撤销对齐、OIDC 130 向量 Golden JSON 与跨语言契约测试均已落地。
- Go 已具备 `serve`、`migrate`、`seed`、`healthcheck`、`import-django` 五个命令，生产配置 fail-closed，`/health`、`/health/live`、`/health/ready` 探针可用。
- 认证闭环、动态路由、部门/菜单/角色/用户/通知/日志/个人中心/文件/图形验证码/Excel 导入导出/OIDC/`import-django` 均由 Go 实现，并保留 Django 同类实现与共享契约。
- `deploy/compose.go.yml`、`deploy/env/go.compose.env` 与 Go 静态生产镜像可用；CI 后端矩阵为 `Django + Go`，包含 Django 与 Go 的静态检查、竞态单测、PG16 集成测试、真实浏览器烟测与双后端生产镜像验证。
- `fastapi/` 及其 compose/env、废弃模型校验模块已删除，活跃代码、脚本、CI 与文档入口只保留 `Django + Go` 口径。

## 模块拓扑与运行边界

```text
go-backend/
  cmd/server/                 # 单二进制：serve / migrate / seed / healthcheck / import-django
  internal/config/            # 环境解析与生产 fail-closed 校验
  internal/platform/          # 信封与错误码、JWT、Redis 黑名单/限流、审计脱敏、文件与头像解码预算
    http/                     # ALLOWED_HOSTS、CORS、受信任代理 X-Forwarded-Proto、RouteRegistry、健康检查
    auth/                     # 密码策略、JWT、Redis 撤销/限流、AccessCache
    audit/                    # 审计上下文与脱敏
    media/                    # 文件/头像预算与 go:embed 默认头像
  internal/db/
    migrations/               # goose SQL，编译时嵌入二进制
    queries/                  # sqlc 输入
    sqlcgen/                  # sqlc 生成代码
  internal/importdjango/      # Django NDJSON 导出包校验与导入
  internal/modules/
    oauth/                    # 登录、刷新、登出、OIDC、验证码
    system/                   # 部门、菜单、角色、用户、通知、日志、导入导出
    information/              # 个人中心、头像
    files/                    # 上传、下载、删除
  openapi.yaml                # 唯一权威契约
  Dockerfile                  # 多阶段构建 distroless/static-debian12:nonroot 静态镜像
```

运行边界：

- `cmd/server` 是唯一装配入口。`serve` 启动 HTTP 服务；`migrate` 只跑 `goose up`，只依赖 `DATABASE_URL`，生产以一次性 Job/容器执行，不在每个实例启动时并发迁移；`seed` 只用于开发与测试；`healthcheck` 请求本机 `/health/ready` 并以退出码报告健康状态；`import-django` 读取 Django NDJSON 导出包并做单事务导入。
- `internal/platform` 提供跨模块横切能力，不反向依赖具体业务模块。业务模块之间只通过显式接口或领域服务调用，不共享可变全局状态。
- HTTP 边界统一解析 `ALLOWED_HOSTS`，仅在请求来源命中 `TRUSTED_PROXY_IPS` 时采信 `X-Forwarded-Proto`，并据此处理安全跳转与外部协议语义；生产拒绝通配符主机与 CORS 通配符。
- `internal/db/queries` 只放静态 SQL；复杂动态筛选（多条件组合、5 级 `data_scope`、排序白名单）使用手写 `pgx` 参数化查询，避免把不可审计的 SQL 拼接塞进模板。
- 敏感字段脱敏、审计日志、文件解码预算都在平台层统一实现，业务模块只声明字段与预算，不各自复制一份规则。
- 默认头像以 `//go:embed default_avatar.png` 内嵌，启动时 `EnsureDefaultAvatar` 原子写入 `MEDIA_ROOT/avatar/default.png`；目标已存在时不覆盖，写入或权限失败时拒绝启动。
- 生产镜像基于 `gcr.io/distroless/static-debian12:nonroot`，以 `10001:10001` 运行静态二进制，不包含 shell、Go 工具链与源码，镜像 `HEALTHCHECK` 调用 `/app/server healthcheck`。
- 生产环境不暴露调试端点；`/health` 只报告进程与必要依赖状态，不泄露配置细节。

## 跨后端契约与安全语义

### 响应与分页

成功响应统一为 `{code: 20000, message, data}`；访问令牌无效使用 `40001`，刷新令牌失效使用 `40002`。Django 保留 `{code, msg, errors, data}` 并在前端边界兼容读取，Go 使用 `{code, message, data}`。分页请求使用 `pageNum`/`pageSize`，响应使用 `{list, total}`。数据库列使用蛇形，Go 导出结构体字段使用标准大驼峰，在序列化边界通过 `json:"camelCase"` 等 struct tag 完成与 JSON 驼峰及数据库列的映射，不在业务层手工拼接。

### 认证与撤销

- Access Token 默认 30 分钟，Refresh Token 默认 7 天，均可配置。
- Refresh Token 轮换通过 Redis 原子一次性消费（`SET NX`）保证同一刷新令牌只可成功使用一次，并发或重复提交旧刷新令牌返回 `40002`；本仓没有整族撤销表。
- 登出同时拉黑当前 Access Token 与提交的 Refresh Token；Access Token 黑名单以 `jti` 为键，TTL 不超过令牌剩余寿命。
- 生产环境 Redis 不可用时，登出与受保护请求的撤销校验 fail-closed；开发环境可以使用显式开启的内存实现，但不能默认静默降级。
- 登录限流使用 Redis Lua 脚本原子计数，账号维度与 IP 维度分别限流；Redis 不可用时登录返回 503，不放行。

### 权限与数据范围

- `data_scope` 五级语义固定为 1 全部、2 本人、3 本部门、4 本部门及下级、5 自定义部门。
- 角色授予在事务内先锁操作者、再锁目标角色，`GrantBoundary` 校验授出权限是操作者权限的子集，越权授予整批失败并回滚，不能用“部分成功但整体 200”掩盖越权失败。
- 批量删除存在两种语义：用户、角色、通知走 `BatchDeleteResult` 的逐项独立事务，返回成功、失败与原因，范围外 ID 按“不可见即不存在”处理，调用方可以安全重试；部门批量删除是整批原子事务，任一 ID 不存在或仍存在批外子部门即报错并整批回滚，不返回逐项结果。
- 角色、权限、菜单变更后必须失效权限缓存；Go 通过 `AccessCache` 递增用户与全局权限版本，Django 通过信号失效缓存，避免旧路由或旧按钮权限残留。

### OIDC

- 仅接受授权码 + PKCE（S256），校验 `state`、`nonce`、issuer、audience、`azp` 与签名算法白名单。
- HTTP、Redis 和数据库各自实现：Django 用 `requests`，Go 用 `net/http`，均 5 秒超时、不跟随重定向；discovery 与 JWKS 进程内缓存 1 小时。JWKS 按 `kid` 缓存并在未知 `kid` 时刷新一次；刷新失败不降级为跳过签名校验。
- JOSE 解析与 JWT 验签使用 `go-jose/v4`，协议判定函数与 Django 共享 Golden JSON 向量；新增 OIDC 决策必须先加向量，再改实现。

## 数据与迁移边界

- Go 全环境 PostgreSQL 16。集成测试使用真实 PG 16（本地 compose 或 CI service），不以 SQLite 模拟行锁、并发与部分索引行为。
- `goose` 迁移从空库一次建到当前 schema，迁移文件通过 `//go:embed` 嵌入二进制，禁止在迁移中回填业务数据；数据回填由 `import-django` 或独立一次性命令完成。
- `import-django` 读取包含 `manifest.json` 与 `tables/` NDJSON 文件的 Django 导出包，按外键拓扑顺序在单个 PostgreSQL 事务中导入；导入前校验 manifest 行数、字节数、SHA-256、必填字段与引用完整性，导入后复核目标库每表计数与校验和并重置自增序列，输出每表行数与校验和。
- 密码哈希原样搬运，不在导入时重新哈希；OIDC 身份、角色关联、部门关联与通知已读关系必须保持。
- Django 与 Go 在迁移期共享同一 PostgreSQL 实例时，只允许一方执行写迁移；切换前先停写、备份并核对 schema。

## Alternatives considered

### 前后端一起推倒重来（Go + React + 新 API）

最强论据：一次性去掉历史包袱，前后端统一语言与工具链，可以按 React 的交互模型重新设计 API，不必长期背负 Vue 时代的字段与路由形状；迁移完成后只有一套新契约，没有双实现同步成本。

否决理由：现有 Vue 前端与 54 个关键端点契约是迁移期间唯一独立的端到端验收标尺。前后端同时重写会让“页面失败是前端还是后端”无法归因，444 个源文件、450 个 vitest 测试条目与 15 个 Playwright spec 的覆盖也会在重写中暂时失效。下游 `JAsset-Admin` 还依赖当前 `frontend/` 基线，同步重做会把一个后端迁移扩大成两个产品迁移。React 前端保留为第二阶段的可选演进，不进入本次重构的关键路径。

### 基于 `go-admin` / `gin-vue-admin` 模板加 `Casbin` 二次改造

最强论据：模板自带用户、角色、菜单、部门、日志与代码生成，RBAC 与后台界面开箱可用，能省掉大量 CRUD 与脚手架时间；`Casbin` 的模型与策略生态成熟，按资源/动作授权是行业常见做法。

否决理由：本仓的核心资产不是 CRUD，而是 5 级 `data_scope`、字段级脱敏、`GrantBoundary` 子集授予与范围盲批量重试这些不变量。`Casbin` 的 RBAC/ABAC 模型与本仓“角色携带数据范围 + 字段权限码 + 委派边界”的语义并不一一对应，接入后仍要重写范围过滤与授予校验，还会多一层策略同步。模板通常绑定自己的前端、表结构与菜单协议，与本仓 Vue 契约和干净表结构冲突，最终会变成“保留模板壳、重写模板核心”，省下的时间在安全语义上又还回去。

### 新开独立仓库（如 `DV-Admin-Go`）而非留在当前仓库

最强论据：独立仓库有独立 CI、发布节奏与权限边界，克隆体积更小，许可证也可以单独选择；Go 团队不必被 Django/FastAPI 的历史迁移与测试拖慢。

否决理由：迁移期最重要的动作是“同一提交内同时改契约、两套实现与测试”。拆仓后 54 个端点契约、Golden JSON 向量、Playwright 真实后端烟测与前端字段契约都需要跨仓对齐版本，任何一次契约变更都要两个 PR 同时合并，回滚也无法原子完成。全仓 719 个提交的单作者历史在拆仓后会丢掉上下文，下游 `JAsset-Admin` 也需要同时跟踪两个上游。只有在 Go 完全接管契约、Django 退场条件明确后，拆仓才值得重新评估。

### 保留 SQLite 本地模式或支持 MySQL（搭配 `GORM`）

最强论据：SQLite 让新成员零依赖启动，测试快且无需容器；MySQL 能兼容部分既有部署与运维习惯；`GORM` 的 CRUD 与关联加载能显著减少样板代码，社区资料也多。

否决理由：生产已经统一 PostgreSQL 16，迁移期再维护 SQLite/MySQL 方言会把行锁、`SELECT ... FOR UPDATE`、部分索引、JSONB、并发事务隔离等关键行为拆成多套测试矩阵，而 `GrantBoundary` 与部门批量删恰恰依赖按 ID 排序的阻塞行锁把校验串行化，绝不能改用 `SKIP LOCKED` 跳过待校验行。`GORM` 的隐式预加载、零值更新与动态条件容易掩盖锁顺序和 SQL 形态，不利于审计越权边界。`sqlc` 把 SQL 留在可评审的 `.sql` 文件里，配合手写动态查询更符合本项目对安全不变量可复核的要求。

### 采用 `Gin` 或 `Huma` 替代 `chi` + 独立 `openapi.yaml`

最强论据：`Gin` 生态大、中间件与示例多，上手快；`Huma` 从 Go 类型生成 OpenAPI，能让契约与处理器天然同源，理论上消除手写 spec 的漂移。

否决理由：`Gin` 的 `Context` 中止语义与绑定约定容易让错误处理分散在处理器里，不利于统一信封与 fail-closed 中间件；`Huma` 的“代码即契约”会把契约评审面收缩到 Go 类型与标签，生成的 spec 可读性和可 diff 性弱于独立文件，也不方便把 54 个关键端点契约、前端字段契约与后续 React 客户端生成统一挂在同一份可评审产物上。`chi` 贴近标准库、中间件显式组合，独立 `openapi.yaml` 可以被静态校验、逐行评审并作为跨语言契约源。若后续漂移成为主要矛盾，再以数据重新评估 `Huma`。

### 将认证体系延后到最后阶段迁移（先做只读日志/通知）

最强论据：先做只读、低风险的日志与通知能快速交付可见价值，避免一开始就卡在 JWT、Redis、OIDC 与密码兼容这些高风险的认证语义上；读接口不写数据，回滚也更容易。

否决理由：本仓几乎所有端点都依赖身份、权限、数据范围与字段脱敏，先做只读也必须先有认证与授权，等于提前实现认证却拿不到登录、刷新、登出与动态路由的完整验收。临时认证桥接会复制一套令牌校验、黑名单与权限缓存逻辑，之后还要再拆一次，安全漂移风险更高。认证先行可以在 Phase 1 就接通现有 Vue 登录与 `/routes`，让真实后端 Playwright 烟测尽早成为回归护栏。

### 不改动 Django 登出行为，仅在 Go 保留即刻撤销 Access Token

最强论据：Django 现有登出已经撤销 Refresh Token，对现有调用方零行为变化，也不必把 Redis 撤销校验引入 Django 的认证链，Phase 0 范围最小、上线风险最低。

否决理由：这会把“登出后 Access Token 是否仍可用”变成后端相关行为。前端在同一套 `AuthStorage` 与请求重试逻辑下切换后端，用户看到的会话终止语义却不同；Access Token 默认 30 分钟，登出后仍可被继续使用，是明确的安全缺口。跨后端契约测试也会被迫编码两种行为，下游 `JAsset-Admin` 继续继承该缺口。Phase 0 必须把 Django 拉齐到同一语义，而不是把漂移固定下来。

## Consequences

### 架构与交付影响

- 仓库收敛为 `Django + Go` 两套替代后端，长期三后端维护成本与 FastAPI 退场门禁问题被消除；下游 `JAsset-Admin` 继续获得稳定的 Django 与 Vue 基线，同时可直接采用 Go 部署主线。
- 前端业务协议、动态路由、组件路径与调用点保持兼容，真实浏览器端到端标尺得以保留；Go 领域层与 Vue 菜单适配解耦，为后续可选前端演进保留边界。
- 生产 Go 镜像以非 root 静态二进制运行，`ALLOWED_HOSTS`、受信任代理 `X-Forwarded-Proto`、OIDC/Redis fail-closed、内嵌默认头像和 `healthcheck` 子命令共同构成可验证的部署边界；根许可证与第三方声明已收口为 MIT 与可追溯记录。
- 代价是仓库仍需长期维护 Django 与 Go 两套实现，跨语言策略需要共享向量或契约测试持续对齐；这是保留下游兼容性与独立部署能力的有意取舍。

### 验证与门禁结果

- 新增或删除路由、模型或跨后端契约时，必须同时通过仓库根静态校验：`python3 scripts/validate_docs.py . --profile generic`、`python3 scripts/validate_api_contracts.py .`、`python3 scripts/validate_model_contracts.py .`、`python3 scripts/validate_route_components.py .`、`python3 scripts/validate_django_migrations.py .`、`python3 scripts/validate_dependency_audit.py` 与 `python3 -m unittest discover -s tests -v`。
- 三端质量门禁覆盖 Django `ruff check` + `pytest`、前端 `pnpm run quality` + `pnpm run build`、Go `go vet ./...` + `go test -race -count=1 ./...` + `golangci-lint run`；CI 的 Go 作业还运行真实 PostgreSQL 16 + Redis 集成测试，契约测试校验 54 个关键端点、Golden JSON、字段权限与导入/委托/拼音契约。
- 真实浏览器烟测分别启动 Django 与 Go 真实 HTTP 服务，共用无 API Mock 的 Playwright 流程；双后端生产镜像通过 `python3 scripts/verify_production_images.py --backend backend|go|all` 验证 compose 配置、fail-closed 启动矩阵、迁移、媒体卷、代理与健康检查。
- FastAPI 下线验收以 `test ! -d fastapi` 和活跃区 `git grep -in "fastapi"` 零匹配为准；`docs/archive/`、`.agents/notes/` 与历史任务记录保留迁移背景。

### 代价、风险与重访条件

- **工具链门槛**：完整验证需要 Go 1.24+、PostgreSQL 16、Redis 与 Docker，新成员环境准备成本上升。通过 `deploy/compose.go.yml`、`go-backend/Makefile`、CI 固定版本和 `serve` 启动错误信息缓解；若团队连续两个迭代无法稳定提供工具链，应暂停扩大 Go 侧范围并重新评估投入。
- **跨语言同步成本**：Django 与 Go 在密码、限流、脱敏、数据范围等语义上仍需持续对齐，Golden JSON 当前只覆盖 OIDC。继续用根契约测试覆盖 grant policy、导入键、拼音与路由，并在契约变化时同步三端测试；每季度复核双后端差异。当 `JAsset-Admin` 完成迁移并不再依赖 `backend/` 与 `frontend/` 基线时，重新评估 Django 退场或单后端形态。
- **`openapi.yaml` 漂移**：手写契约仍可能脱节。当前由 `yaml.v3` + `RouteRegistry` + `chi.Walk` 双向清单测试、静态覆盖校验与关键端点目录兜底；若一个季度内出现两次以上逃过门禁的漂移，重新评估 `Huma` 或代码生成方案，但必须先补齐既有端点的契约测试。
- **`sqlc` 动态筛选上限**：多条件组合、5 级数据范围与排序白名单可能让模板膨胀。`sqlc` 只负责静态 CRUD，动态查询用手写 `pgx` 参数化 SQL；若手写查询超过总查询数 30% 或出现重复实现，重新评估查询层抽象，不得退回字符串拼接。
- **数据导入与切换**：`import-django` 若在外键顺序、密码哈希、OIDC 身份或通知已读关系上出错，会导致登录失败或权限错配。导入前备份，使用 manifest 校验、单事务导入、目标复核与序列重置；计数或校验和不一致时停止切换并保留 Django 为写主库，不得带已知差异上线。
- **性能与查询行为**：Go 侧 PostgreSQL 16 参数化范围过滤与 500 项导入分批契约有测试覆盖，但尚无与 Django 2026-09-07 实测同口径的 Go 耗时基线。容量结论需在目标 PostgreSQL 16 按相同数据规模重新测量；任一关键端点 p95 超过既有基线 20% 且无法收敛时，先做查询与索引优化，不用缓存掩盖一致性缺陷。
- **FastAPI 删除的回滚**：本轮删除是独立可回滚 PR，删除前已有 Django + Go 双后端生产镜像与真实浏览器验证；若后续发现门禁未覆盖的回归，回滚该 PR 恢复历史实现，而不是通过删弱断言或跳过测试推进。
- **许可证与第三方代码**：当前审计确认前端衍生素材为 MIT、SecLists 为 MIT、字体为 SIL OFL-1.1，根许可证为标准 MIT；若未来发现无法重新许可的代码，停止相关收口并保留现状记录约束，不在未确认时发布许可证变更。
