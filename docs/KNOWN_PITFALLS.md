---
ai_summary:
  purpose: "沉淀 DV-Admin 中已验证的命名、权限、迁移、联调和环境陷阱。"
  read_when:
    - "开始 bug 排查前"
    - "修改鉴权、路由、缓存、迁移或联调流程前"
  source_of_truth:
    - "backend/drf_admin/settings.py"
    - "backend/drf_admin/utils/middleware.py"
    - "backend/drf_admin/utils/permissions.py"
    - "frontend/src/store/modules/permission-store.ts"
    - "frontend/vite.config.ts"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "git ls-files backend/drf_admin/settings.py frontend/vite.config.ts"
  stale_when:
    - "已记录陷阱被修复或实现路径迁移"
    - "权限、命名转换、缓存或启动流程变化"
---

# DV-Admin 已知陷阱和常见错误

> 本文档只记录已复现、可验证的项目陷阱和排查路径。

## Purpose

沉淀已复现、可验证的工程陷阱，避免团队和代理重复踩坑。

## Source of truth

- `backend/drf_admin/settings.py`
- `backend/drf_admin/utils/middleware.py`
- `backend/drf_admin/utils/permissions.py`
- `frontend/src/store/modules/permission-store.ts`
- `frontend/vite.config.ts`

## Key facts

- 命名转换、权限白名单、双后端契约差异是高频误读点。
- 每条陷阱都应能映射到代码路径、配置项或可执行命令。
- 新陷阱需要先有复现证据再进入本文档。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- full: `pnpm --dir frontend run quality`

## Stale when

- 陷阱对应代码被删除、替换或彻底修复。
- 新增高频陷阱但未回写本文档。

---

## 命名转换陷阱

### 陷阱 1：手动转换命名格式

**问题描述：**
开发者在前端或后端手动转换命名格式（camelCase ↔ snake_case），导致数据不一致。

**错误示例：**
```typescript
// 前端错误：手动转换为 snake_case
const data = {
  user_name: 'admin',  // 错误！应该用 userName
  dept_id: 1           // 错误！应该用 deptId
}
```

```python
# 后端错误：手动转换为 camelCase
return Response({
    'userName': user.username,  # 错误！应该用 user_name
    'deptId': user.dept_id      # 错误！应该用 dept_id
})
```

**正确做法：**
- 前端始终使用 camelCase
- 后端始终使用 snake_case
- 让中间件自动处理转换

**相关配置：**
- Django: `djangorestframework_camel_case.middleware.CamelCaseMiddleWare`
- Go: 响应格式统一为 `{code, message, data}`

---

### 陷阱 2：日志中的命名格式

**问题描述：**
查看后端日志时，发现字段名是 snake_case，误以为是前端传错了。

**解释：**
这是正常现象。中间件在日志记录之后才进行转换，日志中看到的是原始格式。

**验证方法：**
检查前端实际发送的请求（浏览器开发者工具 Network 面板）。

---

## 数据库迁移陷阱

### 陷阱 3：迁移文件冲突

**问题描述：**
执行 `migrate` 时报错，提示迁移文件冲突或找不到迁移文件。

**解决方案：**
```bash
# 删除所有迁移文件
find ./ -type d -name "migrations"|grep -v "venv" |xargs rm -rf

# 重新创建迁移
uv run python manage.py makemigrations oauth system --env dev

# 执行迁移
uv run python manage.py migrate --env dev
```

**预防措施：**
- 提交代码前确保迁移文件已包含
- 多人协作时，先 pull 再创建新迁移

---

### 陷阱 4：SQLite 到生产数据库迁移

**问题描述：**
开发环境使用 SQLite，生产环境使用 PostgreSQL 16（或兼容的 MySQL 8），迁移时出现数据类型、约束或序列不兼容。

**常见问题：**
- SQLite 的 `BOOLEAN` 在 MySQL 中是 `TINYINT(1)`，PostgreSQL 使用原生 `boolean`
- SQLite 的 `JSON` 字段处理方式与 PostgreSQL `jsonb` 或 MySQL `JSON` 不同
- 自增主键起始值不同；PostgreSQL 显式主键导入后序列不会自动追上最大值
- PostgreSQL 与 MySQL 的锁等待、唯一约束和事务可见性行为不能互相外推

**解决方案：**
1. 使用 Django 的 `dumpdata` 和 `loaddata` 导出导入数据
2. 检查 SQL 兼容性，优先在目标 PostgreSQL 16 容器内跑核心测试
3. 在 PostgreSQL 环境下重新运行测试
4. 如果通过 MCP 直连本地 SQLite 开发库排查问题，记得它只反映开发环境数据，不应直接据此判断生产 PostgreSQL 的查询、锁或字段行为
5. 显式主键种子导入后执行 `bootstrap_seed` 的序列同步，或在 PostgreSQL 上单独运行 `sqlsequencereset`

---

### 陷阱 4.1：显式主键种子导致 PostgreSQL 主键冲突

**问题描述：**
`init_data.json` 为权限、角色、用户指定固定主键，`loaddata` 不会推进 PostgreSQL 自增序列。随后新增用户或权限时，数据库仍从 `1` 开始分配主键，触发 `duplicate key value violates unique constraint`。

**已验证事实：**
- Django 的 `sequence_reset_sql(no_style(), apps.get_models())` 会按每张表当前最大主键重排序列。
- `bootstrap_seed` 在 `connection.vendor == "postgresql"` 时执行该语句，SQLite 上跳过。
- 该命令只允许空业务库导入；已有用户或权限记录时必须显式 `--force`，避免重复种子覆盖初始化数据。

**解决方案：**
1. 生产初始化使用 `deploy/compose.django.yml` 的 `ops` profile：`docker compose ... --profile ops run --rm init-data`。
2. 手工导入时运行 `uv run python manage.py bootstrap_seed --env pro`，不要直接 `loaddata` 后继续写入。
3. 发现冲突时先备份，再执行 `uv run python manage.py sqlsequencereset system oauth --env pro` 并应用输出 SQL。

---

### 陷阱 4.2：Go 迁移脚本、sqlc 模型与导入约束漂移

**问题描述：**
直接修改 Go 迁移或 sqlc 模型而不同步 importdjango 约束，部署后会出现列长度、可空、唯一约束或多对多关系与 Django 不一致。

**已验证事实：**
- Go 当前迁移基线为 `go-backend/internal/db/migrations/00001_init.sql`，模型为 `go-backend/internal/db/sqlcgen/models.go`
- `go-backend/internal/importdjango/bundle.go` 声明导入表列、可空、长度、唯一约束与关系表约束
- `scripts/model_go_validation.py` 对迁移 SQL、sqlc 模型与 importdjango 做表/字段/可空/默认值/唯一/索引/多对多全维度校验
- Go 启动不会自动建表；`migrate` 是独立命令且只依赖 `DATABASE_URL`
- 生产启动对数据库协议、Redis、密钥、`ALLOWED_HOSTS`、媒体目录和弱密码配置 fail-closed

**解决方案：**
1. 模型变更同时更新 goose 迁移、sqlc 模型与 importdjango 约束，并运行 `python3 scripts/validate_model_contracts.py .`
2. 迁移必须先在空 PostgreSQL 16 上验证，再验证既有数据升级；`seed` 仅允许 development/test
3. 生产通过独立 `migrate` 服务或单例 Job 执行，成功后再启动 `api`/`serve`
4. 不允许多副本应用入口并发迁移；迁移失败时阻断发布并保留旧应用版本

---

## 认证授权陷阱

### 陷阱 5：Token 过期处理

**问题描述：**
前端收到 401 错误后，没有正确刷新 Token，导致用户被强制登出。

**正确处理流程：**
1. 收到 401 错误
2. 检查是否有 Refresh Token
3. 使用 Refresh Token 获取新的 Access Token
4. 保存后端轮换返回的新 Refresh Token；旧令牌不能再次使用
5. 原请求只重试一次
6. 如果刷新失败或重试后仍返回 `40001`，跳转登录页

Go 多实例部署必须保持 Redis 可用，才能跨进程原子消费 Refresh Token；Redis 未初始化时的内存降级只用于非生产单进程。生产环境 Redis 未初始化或命令执行失败时，刷新流程都失败关闭，不签发新令牌。

**相关代码：**
- 前端：`frontend/src/composables/auth/useTokenRefresh.ts`
- 后端：`backend/drf_admin/apps/oauth/views/oauth.py`

---

### 陷阱 5.1：Django 未捕获的 RedisError 被全局异常处理映射为 HTTP 507

**问题描述：**
认证撤销或限速直接访问 Redis 时，如果 `RedisError` 逃逸到 DRF 全局异常处理，响应会变成 HTTP 507，而不是失败关闭的 503。

**原因：**
`backend/drf_admin/utils/exceptions.py` 的 `exception_handler` 将 `DatabaseError` 和 `RedisError` 统一映射为 `507`；安全存储故障必须在业务边界捕获后抛出明确的 `APIException`。

**正确做法：**
在 `access_revocation.py` 中仅捕获 `login_throttle.REDIS_ERRORS` 及 Redis 连接配置错误，统一抛出 `AccessRevocationUnavailable`（`status_code = 503`），不要捕获宽泛 `Exception`，也不要在故障时降级 LocMem 或返回“未撤销”。

**相关代码：**
- `backend/drf_admin/utils/exceptions.py`
- `backend/drf_admin/apps/oauth/access_revocation.py`

---

### 陷阱 5.2：登出测试不能用不携带 Token 的 force_authenticate

**问题描述：**
用 `client.force_authenticate(user=user)` 调登出接口时没有真实 Bearer JWT，`LogoutAPIView` 读取 `request.auth` 的 `jti` 与 `exp` 会失败或无法验证撤销效果。

**原因：**
登出必须直接信任已认证的 `request.auth` 写入 Access Token 撤销状态，不能静默跳过；`force_authenticate` 只伪造用户时不会提供待撤销的令牌对象。

**正确做法：**
登出与撤销回归测试先通过登录接口获取真实 Access/Refresh Token，再携带 `Authorization: Bearer <accessToken>` 请求；验证撤销后原 Access 返回 `401/40001`。

**相关代码：**
- `backend/drf_admin/apps/oauth/views/oauth.py`
- `backend/drf_admin/apps/oauth/test_session.py`
- `backend/drf_admin/apps/oauth/test_logout_revocation.py`

---

### 陷阱 6：权限验证顺序

**问题描述：**
新增 API 后，前端调用返回 403，但用户明明有权限。

**可能原因：**
1. API 路径未添加到权限白名单（如果不需要权限）
2. 权限标识未正确配置
3. 用户角色未关联权限

**检查步骤：**
```python
# 1. 检查权限白名单
# backend/drf_admin/settings.py
WHITE_LIST = [
    '/api/v1/oauth/login/',
    # ...
]

# 2. 检查权限标识
# 数据库中 system_permissions 表的 perm 字段

# 3. 检查角色-权限关联
# 数据库中 system_roles_to_system_permissions 表
```

---

### 陷阱 6.1：只给列表加数据范围过滤

**问题描述：**
用户列表看起来已经隔离，但详情、下拉选项、密码重置、批量删除或统计接口仍直接使用全表查询，导致越权探测、写入或聚合泄露。

**正确做法：**
- 数据范围必须覆盖同一资源的所有对象级读写、聚合及导入导出路径，不能只覆盖分页列表
- 范围外 ID 与真实不存在 ID 统一返回 404，避免泄露对象是否存在
- 批量操作先确认所有目标都存在且可见，再执行一次写入；禁止部分成功
- 创建用户或变更部门时校验目标部门范围，不能只校验被修改用户当前是否可见

**相关代码：**
- Django：`drf_admin/apps/system/services/data_scope.py`、`views/users.py`、`views/logs.py`
- Go：`go-backend/internal/modules/system/data_scope.go`、`user_service.go`、`log_service.go`

---

### 用户导入：部分失败不代表整批未入库

用户导入返回 `validCount`、`skippedCount`、`invalidCount` 和 `messageList`；有效行可能已入库，重复提交行属于幂等跳过，不能仅因存在失败行就提示“上传失败”或跳过列表刷新。

- 全部成功：成功提示并关闭导入抽屉；部分成功：警告提示成功/失败数量并保留失败明细；全部失败：错误提示并保留失败明细。
- 只要 `validCount > 0` 就通知用户列表刷新；零条记录不提示成功、不刷新。请求异常不伪造导入数量。
- 开始新的提交时清除上一次结果，避免异常后旧明细被误认为本次结果；查看或关闭明细不重复触发刷新。
- 实现及回归：`frontend/src/views/system/user/components/UserImport.vue`、同目录 `__tests__/user-import.spec.ts`。这是同步导入的反馈修复，不引入异步任务、任务历史或自动重试。
- 浏览器回归：`frontend/e2e/user-management.spec.ts` 使用真实 Chromium 和隔离 Mock API 验证部分成功后的列表刷新、失败明细保留及再次提交异常后的旧结果清理；不作为真实后端入库验证。

---

### 陷阱 6.2：角色权限变化后仍命中旧权限缓存

**问题描述：**
管理员已经为角色授权或撤权，重新登录后动态菜单已经变化，但关联用户访问接口时仍沿用变更前的权限，造成错误的 403 或撤权后仍返回 200。

**原因：**
权限判断缓存以用户为单位，而授权入口修改的是角色与权限的多对多关系。若 Django 没有加载对应 signal，或 Go 只更新角色关系而未清理关联用户缓存，数据库与运行时权限会短暂或持续不一致。

**正确做法：**
1. Django 的 `SystemConfig.ready()` 必须加载 `apps/system/signals.py`，由 `m2m_changed` 清理关联用户权限缓存。
2. Go 的角色授权服务必须清理所有关联用户的权限与菜单缓存。
3. 权限闭环测试必须使用新登录会话，并同时验证动态菜单、按钮和受保护 API；不能只断言数据库关系已更新。

**相关代码：**
- Django：`backend/drf_admin/apps/system/apps.py`、`backend/drf_admin/apps/system/signals.py`
- Go：`go-backend/internal/modules/system/role_service.go`
- 双后端浏览器闭环：`frontend/e2e/real-backend-smoke.spec.ts`

---

### 陷阱 6.3：菜单改名或删除后仍返回旧路由与权限

**问题描述：**
管理员修改菜单标题后，用户重新登录仍看到旧标题；删除菜单或其按钮权限后，动态路由虽然可能消失，但受保护 API 仍可能返回 200。

**原因：**
菜单更新和权限对象删除并不等同于角色授权接口变更。Django 级联删除角色-权限中间表时不会可靠触发 `m2m_changed`；Go 若只在 `RoleService` 清缓存，`MenuService` 更新或删除已授权对象时会保留旧的用户菜单和权限缓存。

**正确做法：**
1. Django 在权限对象删除前查询关联角色用户，并清除这些用户的权限缓存。
2. Go 在已授权菜单或按钮更新、删除前确定受影响用户，写入成功后同时清除权限和动态菜单缓存。
3. 菜单写入闭环使用新登录会话验证改名后的侧栏标题，并在删除菜单及子按钮后同时验证路由消失和受保护 API 返回 403。

**相关代码：**
- Django：`backend/drf_admin/apps/system/signals.py`
- Go：`go-backend/internal/platform/auth/access_cache.go`、`go-backend/internal/modules/system/menu_service.go`
- 双后端浏览器闭环：`frontend/e2e/real-backend-smoke.spec.ts`

---

### 单点登录回调报 redirect_uri 不匹配

**问题描述：**
点"企业账号"后身份提供方直接报 `redirect_uri` 无效，或回调后兑换授权码返回"身份提供方校验失败"。

**原因：**
授权请求和换 token 请求都使用服务端 `OIDC_REDIRECT_URI`，身份提供方要求它与客户端登记的回调地址逐字符一致，协议、端口、末尾斜杠任何一处不同都会拒绝。

**解决方案：**
在身份提供方登记前端回调地址 `<前端域名>/oidc/callback`，并把同一个值写入 `OIDC_REDIRECT_URI`。前端不传 `redirect_uri`，所以不能靠前端配置修正。

**相关代码：**
- `backend/drf_admin/apps/oauth/oidc_policy.py`、`go-backend/internal/modules/oauth/oidc_policy.go`
- `frontend/src/router/index.ts`

---

### 不要把 code 加进日志脱敏关键词

**问题描述：**
为了隐藏授权码，想把 `code` 加进操作日志的敏感关键词列表。

**原因：**
关键词按子串匹配，`code` 会让角色、字典、权限等业务对象的 `code` 字段全部被脱敏，操作日志失去排查价值。

**解决方案：**
单点登录接口的请求字段命名为 `authorizationCode` 和 `flowSecret`，它们已经命中现有的 `authorization`、`secret` 关键词，不需要修改脱敏列表。新增敏感字段时优先调整字段名，而不是扩大关键词。

**相关代码：**
- `backend/drf_admin/utils/middleware.py`、`backend/drf_admin/utils/audit.py`
- `go-backend/internal/platform/audit/middleware.go`

---

### 退出后点"企业账号"会直接登录回来

**问题描述：**
用户退出后在登录页点"企业账号"，没有输入密码就又登录进来了。

**原因：**
身份提供方的会话仍然有效。现在的退出流程会先调用 `GET /api/v1/oauth/oidc/end-session/`，拿到 IdP 的 `end_session_endpoint` 后跳过去结束会话；但如果 IdP 的 discovery 没有声明 `end_session_endpoint`，就只能做本地退出，问题仍会出现。

**解决方案：**
确认 IdP 的 discovery 文档包含 `end_session_endpoint`，并在 IdP 里把 `<前端地址>/dashboard`（或 Django 的 `OIDC_POST_LOGOUT_URI`）登记为允许的退出回跳地址。不支持 RP 退出的 IdP 只能让用户自行到 IdP 退出。

**相关代码：**
- `frontend/src/store/modules/user-store.ts`
- `backend/drf_admin/apps/oauth/oidc_policy.py`、`go-backend/internal/modules/oauth/oidc_policy.go` 的 `end_session_url`

---

### 迁移数据时漏掉单点登录绑定

**问题描述：**
用 `dumpdata system` 导出 Django 数据再导入 Go（或反过来）后，已经绑定过的单点登录用户首次登录又被当成新用户，开通了一个带后缀的重复账号。

**原因：**
身份绑定表 `oauth_oidc_identities` 属于 `oauth` 应用，只导出 `system` 应用会漏掉它。

**解决方案：**
导出时同时包含 `oauth` 应用（`dumpdata system oauth`）；Go 导入顺序已把 `oauth.oidcidentity` 排在 `system.users` 之后。

**相关代码：**
- `go-backend/internal/importdjango/bundle.go`

---

## 前端开发陷阱

### 陷阱 7：动态路由缓存

**问题描述：**
修改后端菜单配置后，前端路由没有更新，仍然显示旧菜单。

**原因：**
前端缓存了路由数据，没有重新获取。

**解决方案：**
1. 清除浏览器 localStorage
2. 重新登录
3. 或者在代码中添加路由刷新逻辑

**相关代码：**
- `frontend/src/store/modules/permission-store.ts`

---


### 陷阱 9：组件自动导入

**问题描述：**
创建了新组件但无法使用，提示组件未定义。

**原因：**
Vite 的组件自动导入配置问题。

**解决方案：**
1. 检查组件是否在 `src/components/` 目录下
2. 检查组件命名是否符合规范（PascalCase）
3. 重启开发服务器

**配置文件：**
- `frontend/vite.config.ts` 中的 `Components` 配置

---

### backdrop-filter / filter / transform 会接管 fixed 后代的定位

**问题描述：**
给侧栏或顶栏宿主加玻璃模糊或进场位移后，mix 布局移动端的抽屉侧栏、遮罩等 `position: fixed` 后代不再相对视口定位，而是被限制在宿主盒子里。

**原因：**
`backdrop-filter`、`filter`、`transform`（包括动画结束后残留的 transform）都会让元素成为 fixed 后代的包含块。

**解决方案：**
1. 玻璃统一用 `foundation/_glass.scss` 的 `ff-glass` mixin，模糊画在 `::before` 上，不放在宿主上
2. 壳层宿主不写 `filter` / `transform`；进场动画用 `animation-fill-mode: backwards`，结束后不残留 transform
3. `style-governance.test.ts` 限制 `backdrop-filter` 只能出现在 glass mixin 和 popper skin

**相关代码：**
- `frontend/src/styles/foundation/_glass.scss`
- `frontend/src/utils/__tests__/style-governance.test.ts`

---

### ::before 玻璃层需要宿主 isolation: isolate

**问题描述：**
玻璃面板的模糊底层消失，或整块沉到页面背景后面，面板看起来是透明的。

**原因：**
`::before` 用 `z-index: -1` 垫在内容下方。宿主如果没有建立层叠上下文，这个 -1 会落到祖先的层叠上下文里，排到页面背景之后。

**解决方案：**
宿主设 `isolation: isolate`（`ff-glass` mixin 已包含）；自己手写玻璃层时同样要加。不要用给宿主加 `z-index` 或 `transform` 的办法代替，后者会引出上一条的包含块问题。

**相关代码：**
- `frontend/src/styles/foundation/_glass.scss`

---

### scoped 样式里 @use 的规则改不到 Element Plus 内部元素

**问题描述：**
页面 `<style scoped>` 里 `@use` 了页面样式文件，其中 `.ff-login-page .el-input__wrapper` 之类针对 Element Plus 内部元素的规则不生效。

**原因：**
scoped 编译会给每条选择器的最后一段追加 `[data-v-xxx]`。子组件只有根元素带父组件的作用域属性，`.el-input__wrapper` 这类内部元素没有，所以规则匹配不到。

**解决方案：**
需要改 Element Plus 子元素的页面样式放到全局 `styles/pages/`（在 `pages/index.scss` 引入），以页面根类名收口，例如 `_login.scss` 以 `.ff-login-page` 为根。全局页面样式文件里不允许使用 `:deep(`。

**相关代码：**
- `frontend/src/styles/pages/_login.scss`
- `frontend/src/styles/pages/index.scss`

---

### 深色模式下渐变文字变成纯色

**问题描述：**
用 `-webkit-text-fill-color: transparent` 加 `background-clip: text` 写的渐变文字，在深色模式下显示成普通纯色。

**原因：**
`theme/_dark.scss` 的深色兜底对 `.ff-page-shell *` 等布局容器写了 `-webkit-text-fill-color: currentColor !important`，把 text-fill 强制回填；原 `_minimal-saas.scss` 兼容垫片已全部退场，该兜底是其唯一保留的职责。

**解决方案：**
渐变文字改用 `color: transparent`，再配合 `-webkit-background-clip: text; background-clip: text`，不依赖 text-fill。

**相关代码：**
- `frontend/src/styles/theme/_dark.scss`
- `frontend/src/styles/pages/_dashboard.scss`

---

### mix 布局移动端抽屉菜单为空

**问题描述：**
mix 布局在移动端打开导航抽屉，侧栏里没有任何菜单项，也没法切到其他一级菜单。

**原因：**
移动端不渲染 `MixTopMenu`，而 `permissionStore.mixLayoutSideMenus` 只在它挂载和切换时写入；`useMixLayoutState` 的同步逻辑在 `activeTopMenuPath` 为空或为 `/` 时直接跳过。即使侧栏拿到数据，也只有当前一级菜单的子项。

**解决方案：**
移动端侧栏改用完整菜单树 `permissionStore.routes`，一级路由已是绝对路径，不再拼接顶部菜单前缀（`resolveMixSidebarItemPath`）；桌面端仍用 `mixLayoutSideMenus`。

**相关代码：**
- `frontend/src/layouts/modes/mix/useMixLayoutState.ts`
- `frontend/e2e/shell-layout.spec.ts`

---

### 菜单和按钮图标显示成问号

**问题描述：**
侧栏菜单、页签或页面按钮上的图标显示成一个圆圈问号。

**原因：**
`AppIcon` 找不到名称对应的映射时回落到 `CircleHelp`。菜单图标名来自后端种子数据（例如 `settings`、`role`、`user`），页面里也可能直接写 `<AppIcon name="pencil">`，只要 `icon-map.ts` 没登记就会显示问号；`el-icon-*`、`i-svg:*` 历史前缀与旧别名已不再兼容。

**解决方案：**
在 `frontend/src/components/AppIcon/icon-map.ts` 登记规范主名映射；Django（`backend/init_data.json`）与 Go（`go-backend/internal/db/seed.go`）的种子菜单图标、前端页面和 `IconSelect` 统一使用 `SELECTABLE_APP_ICONS` 中的规范主名，`normalizeMenuIconName` 只做空值兜底。`menu-icon-coverage.spec.ts` 会同时检查两套后端种子菜单图标、页面里写死的图标名以及旧前缀/旧别名不再被兼容，漏配或回流时单测失败。

**相关代码：**
- `frontend/src/components/AppIcon/icon-map.ts`
- `frontend/src/components/__tests__/menu-icon-coverage.spec.ts`

---

### 侧栏悬停预览不能改写展开状态

**问题描述：**
收起侧栏后鼠标扫过一次，刷新页面发现侧栏变成了展开状态。

**原因：**
`appStore.sidebar.opened` 通过 `useStorage` 持久化。如果悬停预览直接调用 `openSideBar`/`closeSideBar`，每次悬停都会写入存储，离开时机不对就会被记成展开。

**解决方案：**
悬停预览只用 `layouts/modes/left/index.vue` 里的组件内状态 `isPeeking`，通过 `BasicMenu` 的 `collapsed` 属性临时按展开渲染；侧栏浮在内容上方，主内容仍按收起宽度留边。

**相关代码：**
- `frontend/src/layouts/modes/left/index.vue`
- `frontend/src/layouts/components/Menu/BasicMenu.vue`

---

### Django 视图里按 camelCase 读请求体永远读不到

**问题描述：**
前端请求体发的是 `refreshToken`，Django 视图里 `request.data.get("refreshToken")` 始终是 `None`。退出登录接口曾因此从来没有撤销过刷新令牌。

**原因：**
`DEFAULT_PARSER_CLASSES` 使用 `CamelCaseJSONParser`，解析时已经把请求体的键转成 snake_case，视图拿到的是 `refresh_token`。

**解决方案：**
视图里按 snake_case 读取（`request.data.get("refresh_token")`），并用测试从 HTTP 层发 camelCase 请求验证，不要只在单元层直接构造 `request.data`。

**相关代码：**
- `backend/drf_admin/settings_helpers.py`
- `backend/drf_admin/apps/oauth/views/oauth.py`

---

### Django 视图没声明权限码时，超级管理员也会被拒绝

**问题描述：**
新增的 `APIView` 在本地测试一切正常，部署后所有人（包括超级管理员）都返回 403。`/oauth/home/` 曾因此对所有用户不可用。

**原因：**
`RBACPermission` 在检查超级管理员之前，就对没有 `required_permissions` 的操作直接拒绝；而测试设置 `settings_test.py` 用的是 `AllowAny`，测试里完全看不出来。

**解决方案：**
每个非白名单视图都声明 `required_permissions`，公开接口显式设置 `permission_classes = []`。权限相关的测试直接调用 `RBACPermission().has_permission(...)`，参考 `utils/test_rbac_permission_contract.py`。

**相关代码：**
- `backend/drf_admin/utils/permissions.py`
- `backend/drf_admin/apps/oauth/test_home.py`

---

### Element Plus 浮层做不了 WAI-ARIA combobox

**问题描述：**
用 `el-popover` 或 `el-autocomplete` 做“输入框 + 结果列表”，读屏软件报出的角色和结构不对：输入框不是 combobox，或者列表被当成 tooltip。

**原因：**
Element Plus 的 popper 默认 `role="tooltip"`，并把 `role`、`aria-label`、`id` 写到浮层内容元素上；`el-autocomplete` 用的是 ARIA 1.0 写法，`role="combobox"` 和 `aria-owns` 在外层 div 上，内部 `<input>` 被设成 `role="textbox"`。

**解决方案：**
需要 combobox 语义时直接在原生 `<input>` 上写 `role="combobox"`、`aria-expanded`、`aria-controls`、`aria-activedescendant`，结果面板用 `<Teleport to="body">` 自己渲染 `role="listbox"` / `role="option"`，定位用 `useElementBounding`，玻璃底色加入 `skins/_popper.scss` 的浮层列表。option 内不放可聚焦控件。

**相关代码：**
- `frontend/src/components/MenuSearch/index.vue`
- `frontend/src/styles/skins/_popper.scss`

---

### Vite 冷启动首次加载重组件会整页重载

**问题描述：**
真实后端 Playwright 冒烟点击侧栏“通知公告”后，页面又回到“用户管理”，等待 `/api/v1/system/notices/page` 直到超时；服务端没有报错。

**原因：**
通知公告页才懒加载 `WangEditor`，它依赖的 `@wangeditor-next/*` 未在 `optimizeDeps.include` 中预构建。Vite 开发态首次发现新依赖会重新预构建并触发 `full-reload`；此时 Vue Router 尚未完成异步组件导航，`window.location` 仍是旧路由，整页重载后便回到用户管理页。

**解决方案：**
1. 在 `frontend/vite.config.ts` 的 `optimizeDeps.include` 预登记 `@wangeditor-next/editor` 与 `@wangeditor-next/editor-for-vue`
2. `playwright-config-governance.test.ts` 断言这两个依赖保持在预构建列表中
3. E2E 点击抽屉“取消”后先等 `.el-drawer` 隐藏，避免离场遮罩拦截侧栏点击

**相关代码：**
- `frontend/vite.config.ts`
- `frontend/e2e/real-backend-smoke.spec.ts`
- `frontend/src/utils/__tests__/playwright-config-governance.test.ts`

---

### 左侧菜单偶发无反应（菜单渲染期改写 `ref`、旧分片回退 HTML 与路由初始化竞态）

**问题描述：**
侧栏菜单偶发点击无反应或地址栏不变。该现象涉及菜单渲染期状态写入、旧分片回退 HTML 和首次动态路由初始化并发三条路径，任一环缺失都会复现。

**约束与做法：**
1. `frontend/src/layouts/components/Menu/components/MenuItem.vue` 的可见子节点与唯一子节点派生必须保持纯只读 `computed`，禁止在模板调用函数内修改 `ref`，否则叶子节点反复构造新对象会触发 Vue 递归更新异常（回归测试：`frontend/src/layouts/components/Menu/components/__tests__/menu-item-regression.spec.ts`）。
2. Vite 懒加载分片发版后，旧页面请求旧 hash 分片时，Nginx `location /` 的 `try_files ... /index.html` 会返回 HTML 200，导致动态导入静默失败、地址栏不变；`deploy/nginx/nginx.conf.template` 必须保持 `location = /index.html` 带 `Cache-Control: no-cache`、`/js|css|fonts|img/` 使用 `try_files $uri =404` + `immutable`（校验：`tests/test_nginx_render.py`），前端通过 `frontend/src/router/chunk-error.ts`（`router.onError` + `vite:preloadError`、`preventDefault`、优先待跳转目标路径与 30 秒 TTL 限流）自动恢复（测试：`frontend/src/router/__tests__/chunk-error.spec.ts`）。
3. 动态路由首次初始化（`frontend/src/plugins/permission.ts`）必须做单飞 Promise 收敛，并在 `frontend/src/plugins/permission.ts` / `frontend/src/store/modules/permission-store.ts` / `frontend/src/store/modules/user-store.ts` 校验会话代数，避免登出或跨标签重置后旧请求写回旧会话路由（测试：`frontend/src/plugins/__tests__/permission-route-init.spec.ts`）。

**相关代码：**
- `frontend/src/layouts/components/Menu/components/MenuItem.vue`
- `deploy/nginx/nginx.conf.template`
- `tests/test_nginx_render.py`
- `frontend/src/router/chunk-error.ts`
- `frontend/src/plugins/permission.ts`
- `frontend/src/store/modules/permission-store.ts`
- `frontend/src/store/modules/user-store.ts`

---

### 前端生产日志裁剪与诊断脱敏边界

**问题描述：**
前端生产/QA 诊断需要保留足够上下文并限制敏感凭据出库；构建裁剪、入口语法兼容与脱敏规则顺序都直接影响现场排障与安全性。

**约束与做法：**
- `frontend/vite.config.ts` 不得启用无差别 `drop_console: true`（会连带删除 `console.warn/error`，导致 QA/生产排障失明），只使用 `pure_funcs: ["console.log", "console.info", "console.debug"]`。
- 入口加载的 `frontend/src/utils/client-diagnostics.ts` 不得使用正则负向后顾（`(?<!...)` / `(?<=...)`），否则 Safari 16.4 以下会在解析期直接白屏；Go 侧 `go-backend/internal/modules/system/client_errors.go` 同样遵循 RE2 无后顾写法。
- 诊断文本脱敏中 `code` / `state` 仅在 URL 查询串（`?`/`&` 之后）打码，不纳入自由文本键值脱敏（避免抹掉 `status code: 401`）；`Bearer` 规则需先于普通键值规则执行，防止 `token: Bearer <val>` 漏出后半段。规则覆盖 Django（`backend/drf_admin/apps/system/views/client_errors.py`）、Go（`go-backend/internal/modules/system/client_errors.go`）与前端 `frontend/src/utils/client-diagnostics.ts`，三端回归测试见 `backend/drf_admin/apps/system/test_client_errors.py`、`go-backend/internal/modules/system/client_errors_test.go`、`frontend/src/utils/__tests__/client-diagnostics.spec.ts`。

**相关代码：**
- `frontend/vite.config.ts`
- `frontend/src/utils/client-diagnostics.ts`
- `backend/drf_admin/apps/system/views/client_errors.py`
- `go-backend/internal/modules/system/client_errors.go`
- `backend/drf_admin/apps/system/test_client_errors.py`
- `go-backend/internal/modules/system/client_errors_test.go`
- `frontend/src/utils/__tests__/client-diagnostics.spec.ts`

---

## 后端开发陷阱

### 陷阱 10：Django 和 Go API 不一致

**问题描述：**
修改了 Django 后端的 API，但 Go 后端没有同步修改，导致前端调用 Go 时出错。

**预防措施：**
1. 修改 API 时，同时修改两个后端
2. 使用统一的 API 文档作为参考
3. 编写集成测试覆盖两个后端

**检查清单：**
- [ ] URL 路径一致
- [ ] 请求参数一致
- [ ] 响应格式一致
- [ ] 错误处理一致

---

### 陷阱 11：Redis 连接失败

**问题描述：**
启动后端时报 Redis 连接错误。

**解决方案：**
1. 检查 Redis 服务是否启动：`redis-cli ping`
2. 检查配置文件中的 Redis 地址
3. 如果不需要 Redis，系统会自动降级到内存缓存

**降级行为：**
- Django: 使用 `LocMemCache`
- Go: 使用内存缓存
- WebSocket: 使用 `InMemoryChannelLayer`

---

### 陷阱 12：CORS 跨域问题

**问题描述：**
前端调用后端 API 时出现 CORS 错误。

**解决方案：**

**Django 配置：**
```python
# backend/drf_admin/settings.py
CORS_ALLOWED_ORIGINS = [
    'http://localhost:9527',
    'http://127.0.0.1:9527',
]
CORS_ALLOW_CREDENTIALS = True
```

**Go 配置：**
```bash
# 环境变量配置 CORS 与 Host 白名单
CORS_ALLOWED_ORIGINS=http://localhost:9527,http://127.0.0.1:9527
ALLOWED_HOSTS=localhost,127.0.0.1
```
```

**前端代理配置：**
```typescript
// frontend/vite.config.ts
server: {
  proxy: {
    '/dev-api': {
      target: 'http://localhost:8769',
      changeOrigin: true,
      rewrite: (path) => path.replace(/^\/dev-api/, ''),
    },
  },
}
```

---

## 环境配置陷阱

### 陷阱 13：环境变量未加载

**问题描述：**
配置了 `.env` 文件，但后端启动时没有读取到配置。

**解决方案：**

**Django：**
```bash
# 使用 --env 参数指定环境
uv run python manage.py runserver --env dev
```

**Go：**
```bash
# 在 go-backend/ 目录设置运行所需环境变量后启动
cd go-backend
export DATABASE_URL=postgresql://dv_admin:dv_admin_password@127.0.0.1:5432/dv_admin
export REDIS_URL=redis://127.0.0.1:6379/0
export SECRET_KEY=compose-dev-change-me
export ALLOWED_HOSTS=localhost,127.0.0.1
go run ./cmd/server serve
```

---

### 陷阱 14：Python 版本不兼容

**问题描述：**
使用 Python 3.9 或更低版本运行项目时出错。

**要求：**
- Django 后端：Python >= 3.11
- Go 后端：Go >= 1.24，不依赖 Python 运行时

**解决方案：**
使用 pyenv 管理多个 Python 版本：
```bash
pyenv install 3.11.0
pyenv local 3.11.0
```

---

### 陷阱 15：Windows 路径长度限制

**问题描述：**
在 Windows 上安装依赖时，提示路径过长错误。

**解决方案：**
1. 打开注册表编辑器
2. 导航到 `HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\FileSystem`
3. 将 `LongPathsEnabled` 设置为 `1`
4. 重启电脑

---

## 性能陷阱

### 陷阱 16：大文件上传超时

**问题描述：**
上传大文件时，请求超时。

**解决方案：**
1. 调整前端超时配置
2. 调整后端请求体大小限制
3. 使用分片上传

**配置（已验证）：**
```bash
# Go: go-backend/internal/config/config.go
MAX_UPLOAD_SIZE=10485760  # 默认 10*1024*1024；非正整数会导致启动失败
```

```typescript
// 前端: frontend/src/utils/request.ts
timeout: 50000,  // 50秒
```

---

## 测试陷阱

### 陷阱 17：测试数据库未隔离

**问题描述：**
运行测试时，修改了开发数据库的数据。

**解决方案：**
Django 测试框架会自动使用测试数据库，确保：
1. 测试配置正确
2. 不要在测试中手动连接生产数据库

---

### 陷阱 18：Go 并发与异步测试未正确处理

**问题描述：**
Go 并发测试出现数据竞争、goroutine 泄漏或依赖固定睡眠导致偶发失败。

**解决方案：**
- 使用 `go test -race -count=1 ./...` 检测数据竞争；异步 goroutine 必须绑定 `context.Context`，并在测试清理时取消并等待退出
- 通过 channel、`sync.WaitGroup` 或带超时的条件等待同步结果，禁止裸 `time.Sleep` 和无限等待
- `go-redis` Pub/Sub 的 `Subscribe` 自带重连，不要另建无界重连循环；关闭时取消 context 并等待 goroutine 结束
- 真实 PostgreSQL 16/Redis 集成测试使用 `integration` build tag 隔离，单元测试不依赖外部服务

---

### 陷阱 19：不要硬编码 Playwright 默认端口

**问题描述：**
执行 `pnpm run test:e2e` 时，如果测试配置或脚本硬编码 Vite 默认端口，E2E 用例可能访问错误地址，导致登录页超时或页面元素找不到。

**已验证事实：**
- 前端开发端口来自 `frontend/.env.development` 的 `VITE_APP_PORT=9527`
- Playwright 配置当前通过 `frontend/playwright.config.ts` 读取 `VITE_APP_PORT` 并生成 `baseURL`

**解决方案：**
1. 运行 E2E 前先确认 `frontend/.env.development` 与 `frontend/playwright.config.ts` 使用同一端口来源
2. 禁止在新脚本中硬编码 `5173` 或其他默认端口
3. CI 与本地保持同一端口配置

---

### 陷阱 20：环境变量样例与 CI 动态 env 必须同步

**问题描述：**
当代码要求某个环境变量必须显式配置时，如果只更新 `.env.example` 或 `.env.test`，但忘记同步 `.github/workflows/quality-gates.yml` 中动态生成的测试环境文件，Django CI 会在读取 settings 阶段提前失败。

**已验证事实：**
- Django `DEFAULT_PWD` 当前通过 `backend/drf_admin/settings.py` 的 `env.str("DEFAULT_PWD")` 读取，不再回退到 `123456`
- 本地测试环境使用 `backend/.env.test`
- GitHub Actions 的 Django job 会重新生成 `backend/.env.test`，必须同步写入 `DEFAULT_PWD`

**解决方案：**
1. 新增必填环境变量时，同时检查 `backend/.env.example`、`backend/.env.test` 和 `.github/workflows/quality-gates.yml`
2. 对 settings 层新增回归测试，确保默认值不会退回弱口令或已弃用配置
3. 修改环境变量后至少运行 `cd backend && uv run pytest`，确认全量测试会收集到 settings 回归测试

---

## 部署陷阱

### 陷阱 21：静态文件 404

**问题描述：**
部署后访问静态文件（CSS、JS、图片）返回 404；或后端头像接口成功返回
`/media/...`，但浏览器错误地从前端 Vite 端口加载，导致图片破损。

**已验证事实：**
- Django/Go 的资料与头像接口可能返回绝对 URL，也可能返回 `/media/...` 相对路径
- 前端通过 `resolveStaticAssetUrl` 使用 `VITE_APP_STATIC_URL` 解析相对路径，绝对 URL 保持不变
- 双后端真实 Playwright smoke 会校验上传后的头像 `naturalWidth > 0`，不仅检查接口成功或 `src` 文本
- Django 的 `static(settings.MEDIA_URL, document_root=settings.MEDIA_ROOT)` 仅在 `DEBUG=True` 时注册媒体路由；生产环境不能依赖把 `/media/` 代理给 Django 来提供文件
- Go 在 `go-backend/cmd/server/app.go` 中挂载 `/media/*`，目录来自 `MEDIA_ROOT`；可以代理给 Go，也可以由 Nginx 读取同一上传目录

**解决方案：**
1. 执行前端构建：`pnpm run build`
2. 将 `dist/` 目录部署到 Nginx
3. 开发环境配置 `VITE_APP_STATIC_URL` 指向当前后端；生产同源部署时，Django 使用 Nginx `alias` 读取媒体目录，Go 可使用反向代理或同样的共享目录方案
4. 新增头像或文件展示入口时复用 `frontend/src/utils/static-asset-url.ts`，不要直接拼接后端地址

**Django 生产 Nginx 配置示例：**

下例假定 Django 的 `MEDIA_ROOT`（开发默认 `backend/drf_admin/media`）在 Nginx 中只读挂载为
`/data/media/`。生产 Compose 已按此路径配置，迁移旧文件见 [媒体部署与回退](MEDIA_DEPLOYMENT.md)；后端写入目录
和 Nginx 读取目录必须指向同一持久化卷，且 Nginx 进程具有目录遍历和文件读取权限。

```nginx
server {
    location / {
        root /usr/share/nginx/html;
        try_files $uri $uri/ /index.html;
    }

    # 同源直通：浏览器请求 /api/v1/...，proxy_pass 不带末尾斜杠
    location /api/ {
        proxy_pass http://backend:8769;
    }

    location ^~ /media/ {
        alias /data/media/;
    }
}
```

生产入口统一使用 `deploy/nginx/nginx.conf.template` 渲染出的配置，前端 `VITE_APP_BASE_API=''`；不要再配置旧 `/prod-api/` 前缀，也不要写成 `/api`，否则会拼出 `/api/api/v1/...`。

`location` 和 `alias` 的末尾都保留 `/`，例如 `/media/files/1/a.txt` 应映射为
`/data/media/files/1/a.txt`。不要将项目根目录或配置目录作为媒体目录公开。

若选择 Go 且由应用提供媒体文件，可将上述媒体 `location` 替换为：

```nginx
location /media/ {
    proxy_pass http://backend:8769/media/;
}
```

这里的 `backend:8769` 必须指向选中的 Go 服务；若改用 `alias`，则共享该服务
实际的 `MEDIA_ROOT`，并确保与 Nginx 读取目录指向同一持久化卷。以上示例沿用现有公开
媒体 URL 行为，不提供私有文件下载鉴权。

验证时使用生产设置（Django 为 `DEBUG=False`）：上传文件后从前端域名访问返回的媒体 URL，
确认响应内容与上传内容一致、头像能够解码显示；通过 API 删除文件后，同一 URL 应返回 404。

---

## 验收与认证回归陷阱

### scoped SCSS 不能只靠源码字符串验收

- Vue scoped 样式中的 `:global(.mobile)` 与嵌套后代选择器组合后，编译结果可能只保留 `.mobile`，导致抽屉定位规则未命中侧栏。
- mix 布局使用普通 `.mobile` 祖先选择器，让 Vue 将作用域标记附加在后代元素上。
- 回归验证同时检查 Sass + Vue 编译后的完整选择器，以及移动端浏览器中的实际定位和抽屉交互；源码中出现选择器不等于样式生效。

### JWT 签发时间精度必须与撤销时间兼容

- 旧实现 python-jose 会将 datetime 类型的 `iat` 截断为整秒，而用户令牌撤销时间包含微秒，可能误拒绝同秒撤销后重新登录签发的令牌。
- Django 当前使用 PyJWT，仍以浮点 `timestamp()` 写入 `iat`，保留真实签发顺序；不能通过截断撤销时间放行同秒旧令牌。
- Go 使用 `golang-jwt/jwt/v5`，签发 `iat`/`session_iat` 为 Unix 秒，解析数值时间声明时通过浮点秒保留纳秒精度（`timeFromUnixFloat`）；不能通过截断撤销时间放行同秒旧令牌。
- 修改密码必须先成功撤销旧令牌，再更新密码；验证既要确认旧令牌返回 401，也要确认新密码重新登录后可以访问受保护接口。

---

## 文档链接校验陷阱

- `scripts/validate_docs.py` 按当前 Markdown 文件所在目录解析相对链接，且不剥离 `<...>` 尖括号；文档内链须使用相对于当前文件的标准路径且不要用尖括号包裹。

---

## 快速排查清单

遇到问题时，按以下顺序排查：

1. [ ] 检查服务是否正常启动
2. [ ] 检查浏览器控制台错误
3. [ ] 检查网络请求（Network 面板）
4. [ ] 检查后端日志
5. [ ] 检查数据库连接
6. [ ] 检查 Redis 连接
7. [ ] 清除浏览器缓存和 localStorage
8. [ ] 重启开发服务器
9. [ ] 查阅本文档

---

**最后更新：** 2026-09-25
**维护者：** DV-Admin Team

**贡献指南：** 发现新陷阱时，请及时更新此文档。
