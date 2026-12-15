# Agent Note: 引入 Go 替代后端替换 FastAPI 的重构架构蓝图

Status: proposed

## Problem

本仓同时维护 `backend/`（Django 5.2 + DRF）与 `fastapi/`（FastAPI + Tortoise ORM）两套面向同一前端的替代后端。核心域已经收敛为 4 个模块（`oauth`、`system`、`information`、`files`），数据面是 8 张业务表（`system_users`、`system_roles`、`system_permissions`、`system_departments`、`system_notices`、`system_notice_reads`、`system_operation_log`、`oauth_oidc_identities`）加 3 张多对多表（`system_users_to_system_roles`、`system_roles_to_system_permissions`、`system_roles_to_system_departments`）。规模不大，但安全与一致性不变量密集：

- 角色 `data_scope` 有 5 级语义（全部、本人、本部门、本部门及下级、自定义部门），用户、日志、通知管理的查询都必须套用同一套范围过滤。
- 角色与权限的授予在事务内经过 `GrantBoundary` 行锁校验，委派管理员只能授出自己权限的子集，写入时先锁操作者再锁目标。
- 用户敏感字段按字段级权限脱敏，读取与写入分别受 `system:users:field:plain`、`system:users:field:write` 控制。
- 新密码策略为 15–128 个字符，带常见密码拒绝列表；存储使用 `pbkdf2_sha256`（600,000 轮），验密同时兼容 `bcrypt` 与 OIDC 开通账号的 `"!"` 禁用前缀。
- 生产配置启动即校验，弱密钥、缺失依赖或危险默认值必须 fail-closed。
- OIDC 走授权码 + PKCE（S256），校验 JWKS、`state`、`nonce` 与签名算法白名单。
- 登录限流与令牌撤销依赖 Redis 原子操作；登录限流不可用时返回 503，生产令牌撤销不允许内存后备。

在这些不变量之上，向 Go 切换还受四重硬约束：

1. 下游 `JAsset-Admin` 仍把本仓 `backend/` 与 `frontend/` 当作上游基线，不能直接移除 Django。Go 后端必须先证明自己能独立承接契约，Django 才有退场讨论空间。
2. 同仓长期维护三套后端（Django + FastAPI + Go）的成本不可持续：迁移期间可以短暂三套并存，但必须有明确的 FastAPI 退场门禁，不能把“再加一套”变成常态。
3. 现有 Vue 3 前端有 444 个源文件、110 个单测文件与 450 个 vitest 测试条目（`pnpm exec vitest list`）、15 个 Playwright spec，并已对齐 FastAPI 口径的 54 个关键端点契约。同步重做前端会丢掉这套现成的端到端验收标尺，把后端迁移变成前后端双重迁移。
4. 仓库根目录 `LICENSE` 是 GPL-2.0，而 `backend/LICENSE` 与 `frontend/LICENSE` 是 MIT；Django 登出只把 Refresh Token 加入黑名单，Access Token 在过期前仍可使用，FastAPI 则会在登出时立即拉黑 Access Token，两者存在安全语义漂移；一旦 Go 加入，`oidc_policy.py` 的跨语言逐字节比对也无法继续作为防漂移手段。

## Proposal

以下 7 项为已拍板决策，后续章节只展开实现边界，不再重新选择方向。

### 决策 1：两步演进，先保前端与契约

第一阶段保留 Vue 3 前端与 FastAPI 口径 API 契约，包括 `{code, message, data}` 信封、`{list, total}` 分页和驼峰 JSON。Go 以原生方式干净实现后端，用现有 Vue 页面与 Playwright 真实后端烟测验收。Go 领域层与 Vue 路由展示适配严格解耦：领域服务不返回 Vue 组件路径或菜单展示结构，路由适配放在独立边界内。第一阶段稳定后，第二阶段再按需另起 React 前端，而不是把前端重写绑进后端迁移。

### 决策 2：留在 `DV-Admin` 仓内，先建后删，长期 `Django + Go`

在仓内新建 `go-backend/`，不新开独立仓库。遵循“先建后删”：Go 达到 100% 功能等价并接管契约校验与真实后端烟测后，再删除 `fastapi/`。长期形态是 `Django + Go` 双后端，Django 服务下游基线，Go 承接新的契约与部署主线。全仓 719 个提交为单一作者，Phase 0 将根目录 `LICENSE` 统一收口为 MIT，消除根目录 GPL-2.0 与子目录 MIT 的冲突。Phase 0 已完成该收口：根 `LICENSE` 现为标准 MIT（`Copyright (c) 2019-present TingRuDeng`，尾部指向 `THIRD_PARTY_NOTICES`），`frontend/LICENSE` 补回 vue3-element-admin 两条上游 MIT 版权行（PanJiaChen、有来开源组织），`backend/LICENSE` 保持原文不变；新增根 `THIRD_PARTY_NOTICES` 记录 vue3-element-admin、SecLists 密码清单（附当前 SHA-256 核验）与 Geist/Geist Mono 字体（SIL OFL-1.1）。

### 决策 3：全环境 PostgreSQL 16，沿用干净表结构与 Django 兼容密码

开发、测试、生产统一 PostgreSQL 16，对齐 `deploy/compose.production.yml` 的 `postgres:16-alpine`。不维护 SQLite/MySQL 方言，也不为本地便利引入第二套数据库行为。表结构沿用 FastAPI 的干净模型：`system_*`、`oauth_*` 与三张多对多表，保留 `created_at`/`updated_at`，不背 Django `AbstractUser` 与 `token_blacklist` 的遗留列。

密码处理对齐 `fastapi/app/core/security.py`：写入使用 `pbkdf2_sha256`、600,000 轮、22 字符盐；验密同时接受 `pbkdf2_sha256`、`bcrypt`（`$2a$`/`$2b$`/`$2y$`）与以 `"!"` 开头的禁用密码。这样既规避 `bcrypt` 72 字节上限，支持 15–128 位密码，又保证 Django 已有账号可以无损登录。新密码在写入前统一执行 15–128 长度校验与常见密码拒绝列表。

### 决策 4：Go 技术栈与实用型模块化单体

核心技术栈：

- HTTP：`chi`
- 数据库：`pgx/v5` + `sqlc` + `goose`
- Redis：`go-redis/v9`
- 日志：标准库 `slog`
- JWT：`golang-jwt/jwt/v5`
- OIDC：`coreos/go-oidc/v3`
- Excel：`excelize`
- 拼音：`go-pinyin`
- 静态检查：`golangci-lint`

采用实用型模块化单体与显式构造函数装配，不引入 Wire、Fx 或重型 DDD 分层。模块边界按业务域切分，依赖通过构造函数参数显式传入，装配入口只有一个，避免隐式依赖图和运行期反射。

### 决策 5：单份权威 OpenAPI 契约

维护 `go-backend/openapi.yaml` 作为唯一权威契约文件。非生产环境可按需挂载 Docs UI，生产默认关闭。该文件纳入静态契约校验，并作为后续 React 生成 TypeScript 客户端的输入。契约变更必须先改 `openapi.yaml`，再改处理器与测试，禁止让处理器成为事实上的唯一契约来源。

### 决策 6：跨后端安全拉齐，用 Golden JSON 取代逐字节比对

Go 继承 FastAPI 的登出语义：登出即刻把当前 Access Token 写入 Redis 黑名单，生产环境 Redis 不可用时 fail-closed，不允许静默放行。Phase 0 已给 `backend/` Django 补齐登出撤销 Access Token，使前端切换后端时行为一致：默认认证类改为 `RevocableJWTAuthentication`，登出在解析刷新令牌前写入 `dvadmin:access:revoked:{jti}`，存储故障返回 503 而不降级 LocMem。

原 `oidc_policy.py` 的逐字节比对升级为跨语言共享的 Golden JSON 测试向量。向量覆盖 discovery 文档校验、PKCE challenge、`state`/`nonce`、签名算法白名单、issuer/audience 校验与错误分支；同一份 JSON 由 Django `pytest` 与 Go `go test` 同跑。逐字节比对在 Golden JSON 覆盖同等决策面之前保留，不能先删旧护栏再补新护栏。Phase 0 已落地 `tests/fixtures/oidc_policy_golden.json`（130 条向量，只存公开 JWK 与预签名 JWT，私钥不落盘）、共享执行器 `scripts/oidc_policy_golden.py` 与 Django/FastAPI 测试入口，并保留 `tests/test_oidc_policy_contract.py` 的逐字节比对。

### 决策 7：Phase 0–4 分阶段路线

Phase 0（已完成）：统一根 `LICENSE` 为 MIT 并新增 `THIRD_PARTY_NOTICES` 与上游版权行；删除 `frontend/src/assets/icons/` 零引用旧 SVG 与 `login-bg.svg`，移除 UnoCSS 本地图标集合配置，并用程序化生成的原创素材替换 `logo.png`、`favicon.ico`、`401.svg`、`404.svg` 与两份逐字节一致的默认头像；补齐 Django 登出撤销 Access Token；抽取共享 `oidc_policy` Golden JSON 向量并通过 Django 与 FastAPI 测试。

Phase 1：`go-backend/` 骨架、`goose` 全量建表 SQL、`seed`、生产 fail-closed 配置、`/health`、`chi` 统一信封与错误码、JWT/黑名单、Refresh Token 原子轮换、Redis 登录限流（503 fail-closed）、`pbkdf2_sha256` 与 15–128 密码策略，以及登录、刷新、登出、`/me`、`/routes`，接通现有 Vue 登录与动态菜单。

Phase 2：部门树（父节点存在性与防循环引用、原子批量删）、菜单树（防循环引用）、角色管理（事务内 `GrantBoundary` 行锁防越权）、用户管理（5 级 `data_scope`、脱敏、中文拼音、`BatchDeleteResult` 范围盲重试、权限缓存），配真实 PG 16 并发集成测试。

Phase 3：通知公告、操作日志与统计/审计脱敏、个人中心与头像解码预算、文件上传删除、图形验证码（Redis Lua 原子消费）、用户 Excel 导入导出、OIDC（PKCE/JWKS/state/nonce + 通过共享 Golden JSON）、`import-django` 子命令。

Phase 4：补齐 `openapi.yaml`，新增 `deploy/compose.go.yml`、`deploy/env/go.compose.env` 与非 root 多阶段静态镜像，切换 `scripts/validate_api_contracts.py`、`scripts/validate_model_contracts.py`、`scripts/verify_production_images.py` 与 `.github/workflows/quality-gates.yml` 为 `Django + Go`，跑通面向 Go 的 Playwright 烟测与生产安全配置矩阵后删除 `fastapi/` 并同步文档。

## 模块拓扑与运行边界

```text
go-backend/
  cmd/server/                 # 单二进制：serve / migrate / seed / import-django
  internal/config/            # 环境解析与生产 fail-closed 校验
  internal/platform/          # 信封与错误码、JWT、Redis 黑名单/限流、审计脱敏、文件与头像解码预算
  internal/db/
    migrations/               # goose SQL
    queries/                  # sqlc 输入
    sqlcgen/                  # sqlc 生成代码
  internal/modules/
    oauth/                    # 登录、刷新、登出、OIDC、验证码
    system/                   # 部门、菜单、角色、用户、通知、日志
    information/              # 个人中心、头像
    files/                    # 上传、下载、删除
  openapi.yaml                # 唯一权威契约
```

运行边界：

- `cmd/server` 是唯一装配入口。`serve` 启动 HTTP 服务；`migrate` 只跑 `goose up`，生产以一次性 Job/容器执行，不在每个实例启动时并发迁移；`seed` 只用于开发与测试；`import-django` 读取 Django 导出数据并做幂等导入。
- `internal/platform` 提供跨模块横切能力，但不得反向依赖具体业务模块。业务模块之间只通过显式接口或领域服务调用，不共享可变全局状态。
- `internal/db/queries` 只放静态 SQL；复杂动态筛选（多条件组合、5 级 `data_scope`、排序白名单）用手写 `pgx` 查询，并保留 `EXPLAIN ANALYZE` 基线，避免把不可审计的 SQL 拼接塞进模板。
- 敏感字段脱敏、审计日志、文件解码预算都在平台层统一实现，业务模块只声明字段与预算，不各自复制一份规则。
- 生产环境不挂载 Docs UI，不暴露调试端点；`/health` 只报告进程与必要依赖状态，不泄露配置细节。

## 跨后端契约与安全语义

### 响应与分页

成功响应统一为 `{code: 20000, message, data}`；访问令牌无效使用 `40001`，刷新令牌失效使用 `40002`。分页请求使用 `pageNum`/`pageSize`，响应使用 `{list, total}`。数据库列使用蛇形，Go 导出结构体字段使用标准大驼峰，在序列化边界通过 `json:"camelCase"` 等 struct tag 完成与 JSON 驼峰及数据库列的映射，不在业务层手工拼接。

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
- 角色、权限、菜单变更后必须失效权限缓存；缓存键包含用户与权限版本，避免旧路由或旧按钮权限残留。

### OIDC

- 仅接受授权码 + PKCE（S256），校验 `state`、`nonce`、issuer、audience、`azp` 与签名算法白名单。
- JWKS 按 `kid` 缓存并在未知 `kid` 时刷新一次；刷新失败不降级为跳过签名校验。
- Golden JSON 向量是跨语言唯一事实来源，Django 与 Go 的测试读取同一文件；新增 OIDC 决策必须先加向量，再改实现。

## 数据与迁移边界

- 全环境 PostgreSQL 16。测试使用真实 PG 16（本地 compose 或 CI service），不以 SQLite 模拟行锁、并发与部分索引行为。
- `goose` 迁移从空库一次建到当前 schema，禁止在迁移中回填业务数据；数据回填由 `import-django` 或独立一次性命令完成。
- `import-django` 按外键拓扑顺序导入，使用稳定业务键做幂等 upsert；导入前校验行数、必填字段与引用完整性，导入后输出每表计数与校验和。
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

## Acceptance criteria

以下门禁全部在仓库根目录或对应子目录执行，退出码为 0 且输出符合预期才算通过。迁移期允许新增测试与脚本，但不允许用跳过、忽略或降低断言的方式过门禁。

### Phase 0：许可证、Django 撤销与 Golden JSON

- 根许可证：`head -3 LICENSE` 输出 MIT 标题；`git grep -n "GNU GENERAL PUBLIC LICENSE" -- LICENSE` 无输出；`backend/LICENSE`、`frontend/LICENSE` 保持 MIT。
- Django 登出撤销：`cd backend && uv run pytest drf_admin/apps/oauth/test_logout_revocation.py -q` 通过；新增用例覆盖“登出后原 Access Token 访问受保护端点返回 401/40001”“其他用户的 Access Token 不受影响”“Redis 不可用时生产配置拒绝放行”。
- Golden JSON：新增 `tests/fixtures/oidc_policy_golden.json`，Django `pytest` 读取并通过；`python3 -m unittest tests.test_oidc_policy_contract -v` 继续通过，逐字节比对在 Go 通过同一向量前不得删除。
- 文档与结构：`node ~/.agents/skills/write-notes-like-deepseek/scripts/verify-agent-note-tree.ts`、`node ~/.agents/skills/write-notes-like-deepseek/scripts/verify-agent-note-format.ts`、`node ~/.agents/skills/write-notes-like-deepseek/scripts/verify-archived-agent-notes.ts` 均退出 0；`python3 scripts/validate_docs.py . --profile generic` 退出 0。

### Phase 1：认证闭环与前端接通

- 构建与静态检查：`cd go-backend && go build ./... && go test ./... && golangci-lint run` 全部退出 0。
- 迁移：在空 PostgreSQL 16 上执行 `goose -dir internal/db/migrations postgres "$DATABASE_URL" up`，退出 0；重复执行 `up` 无变更；`goose status` 显示全部 applied。
- 健康检查：`curl -fsS http://127.0.0.1:8769/health` 返回 200 且 body 不含密钥、连接串或版本细节。
- 认证端点：登录、刷新、登出、`/me`、`/routes` 的契约测试通过；`/routes` 返回的菜单能被现有 Vue 动态路由消费。
- 令牌轮换：并发刷新同一 Refresh Token 仅一个成功，其余返回 `40002`；旧 Access Token 在登出后立即失效。
- 限流：账号连续失败达到阈值后登录被拒；停止 Redis 后登录返回 503，而不是放行。
- 密码：`pbkdf2_sha256` 新哈希可被 Django 校验；`bcrypt` 旧哈希与 `"!"` 禁用账号行为有测试覆盖；14 位与 129 位密码被拒。
- 真实前端：在 `scripts/real_backend_playwright.py` 的 `DEFAULT_FRONTEND_PORTS` 增加 `Go: 9532`，执行 `cd go-backend && RUN_REAL_BACKEND_PLAYWRIGHT=1 go test ./internal/integration/... -run TestLiveHTTP -v` 通过，至少覆盖登录、动态菜单、登出；端口与 `frontend/playwright.real-backend.config.ts` 的 `REAL_FRONTEND_PORT` 约定一致。

### Phase 2：系统管理不变量

- 并发测试：`cd go-backend && go test -race -count=1 ./internal/modules/system/...` 在真实 PG 16 上通过，覆盖部门批量删、角色授予、用户批量删。
- 部门树：父节点不存在、将自身或任意后代设为父节点（循环引用）均被拒，合法的跨层修改父节点允许；部门批量删除是整批原子事务，按 ID 排序 `SELECT ... FOR UPDATE` 锁定后校验，任一 ID 不存在或仍存在批外子部门即报错并整批回滚。
- 菜单树：循环引用被拒；菜单变更后权限缓存失效，旧路由不再下发。
- 角色授予：委派管理员授出超出自身权限的权限码返回失败；并发授予下 `GrantBoundary` 行锁顺序稳定，无死锁重试掩盖越权。
- 数据范围：5 级 `data_scope` 的参数化矩阵测试全部通过，用户、日志、通知管理三类查询使用同一套范围语义。
- 脱敏：无字段权限时敏感字段不出现在响应；写入被拒并返回明确错误码；有权限时原值可见。
- 批量重试：`BatchDeleteResult` 对范围外 ID 返回不可见/不存在，重复调用结果稳定；不存在“越权成功但整体 200”的分支。
- 拼音与缓存：中文姓名全拼与首字母写入正确；角色/菜单变更后缓存版本递增，旧缓存不再命中。

### Phase 3：业务功能与 OIDC 对齐

- 功能回归：通知公告、操作日志与统计、个人中心、头像、文件上传删除、图形验证码、Excel 导入导出均有 Go 测试通过。
- 验证码：Redis Lua 原子消费，重复提交同一验证码只成功一次；生产环境 Redis 不可用时不静默降级或跳过验证码校验（fail-closed）。
- 文件与头像：超过解码预算的图片被拒，错误可观察；上传、下载、删除的权限与数据范围校验通过。
- Excel：导入模板、错误行报告、导出字段与现有前端契约一致；`.xlsx` 之外的文件被拒。
- OIDC：`go test ./internal/modules/oauth/... -run OIDC` 通过共享 Golden JSON；伪造 `state`、错误 `nonce`、未知 `kid`、弱算法均被拒；Django 侧同一向量测试同时通过。
- 导入：`go-backend migrate` 后执行 `import-django`，每表行数与校验和与源库一致；重复执行幂等；外键顺序与 OIDC 身份关联正确。

### Phase 4：契约切换与 FastAPI 下线红线

- 静态契约：`python3 scripts/validate_api_contracts.py .`、`python3 scripts/validate_model_contracts.py .`、`python3 scripts/validate_route_components.py .`、`python3 scripts/validate_docs.py . --profile generic` 全部退出 0，且校验目标已切换为 `Django + Go`。
- 路由清单：Go 路由清单测试枚举真实 `chi` 路由，54 个关键端点全部注册，方法、路径、权限码与 `openapi.yaml` 一致；未注册、删除或方法漂移都会失败。
- 生产镜像：扩展 `scripts/verify_production_images.py` 支持 `--backend go` 后，`python3 scripts/verify_production_images.py --backend go` 退出 0；镜像以非 root 用户运行，多阶段构建，生产配置矩阵中的弱配置全部 fail-closed。
- CI：`.github/workflows/quality-gates.yml` 的后端矩阵为 `Django + Go`，Go 作业包含 `go test -race`、`golangci-lint`、真实 PG 16 集成测试与契约校验；Django 作业保持现有 `ruff` 与 `pytest`。
- 真实后端烟测：面向 Go 的 Playwright 真实后端烟测在 CI 通过，覆盖登录、动态菜单、用户/角色/部门/菜单/通知/日志/文件/个人中心关键流程；Django 烟测同时保持通过。
- 下线条件：只有以上门禁全部为绿，且完成至少一次 `Django + Go` 双后端同时可部署的发布验证，才允许删除 `fastapi/`。删除后执行 `test ! -d fastapi` 与 `git grep -n "fastapi" -- backend frontend scripts deploy go-backend .github docs` 审计，活跃代码、脚本、CI 与文档入口不得再引用 FastAPI；`docs/archive/` 与 `.agents/notes/` 中的历史记录可以保留。
- 笔记流转：FastAPI 删除与文档同步完成后，执行 `git mv .agents/notes/proposed/architecture/2026-12-14-go-backend-architecture-and-fastapi-replacement.md .agents/notes/implemented/architecture/2026-12-14-go-backend-architecture-and-fastapi-replacement.md`，把 `Status: proposed` 改为 `Status: implemented`，将 `## Proposal` 改为 `## Decision`，把 `## Acceptance criteria` 与 `## Risks` 折进 `## Consequences`，再跑三支笔记校验与 `python3 scripts/validate_docs.py . --profile generic`。

## Risks

### 工具链门槛与本地开发成本

- 风险：本地必须同时具备 PostgreSQL 16 与 Go 1.24+，否则无法运行完整测试；新成员的环境准备时间上升。
- 缓解：提供 `deploy/compose.go.yml` 与 `go-backend/Makefile` 一键起库、迁移、测试；CI 固定 Go 与 PG 镜像版本；`serve` 启动时输出缺失依赖的明确错误。
- 止损：若团队连续两个迭代无法稳定提供工具链，暂停 Phase 2 之后的开发，保留 FastAPI 作为唯一在维护的替代后端，Go 代码不进入发布路径。

### 跨语言长期同步成本

- 风险：Django 与 Go 长期并存，密码、限流、脱敏、数据范围等语义仍可能出现漂移；Golden JSON 目前只覆盖 OIDC。
- 缓解：把密码策略、登录限流、字段脱敏也纳入共享向量或跨语言契约测试；每季度跑一次双后端契约对比；在 `AGENTS.md` 与文档中明确两套实现的同步责任。
- 重访条件：`JAsset-Admin` 完成迁移并不再依赖 `backend/` 与 `frontend/` 基线时，重新评估 Django 退场与单后端形态；若届时 Go 已完全接管契约，可把 Django 降为只读归档。

### 独立 `openapi.yaml` 漂移

- 风险：手写契约可能与 `chi` 路由、请求/响应结构脱节，React 客户端生成后才发现字段不一致。
- 缓解：静态契约校验、路由清单测试、`openapi.yaml` 与实际响应的快照对比、生成 TS 客户端并纳入类型检查；契约变更必须同一提交更新实现与测试。
- 重访条件：若一个季度内出现两次以上逃过门禁的契约漂移，重新评估 `Huma` 或代码生成方案，但必须先补齐现有 54 个端点的契约测试。

### `sqlc` 对复杂动态筛选的上限

- 风险：多条件组合、5 级数据范围、排序白名单与分页会让 `sqlc` 模板膨胀，或迫使团队拼接 SQL，削弱可审计性。
- 缓解：`sqlc` 只负责静态 CRUD；动态查询用手写 `pgx` + 参数化 SQL，集中放在模块查询层，配 `EXPLAIN ANALYZE` 基线与注入测试。
- 重访条件：若手写查询超过总查询数的 30%，或动态筛选出现重复实现，重新评估查询层抽象；不得退回字符串拼接。

### Phase 4 删除 `fastapi/` 的不可逆风险

- 风险：门禁未覆盖的边角功能随 `fastapi/` 一起删除，或回滚时发现 Go 镜像不可用。
- 缓解：Phase 4 全绿前不删 `fastapi/`；删除前保留一次完整双后端发布验证与数据库备份；删除提交独立可回滚；Go 镜像与 compose 文件先在预发验证。
- 止损：任一红门禁未通过，停止删除并把本笔记改为 `Status: rejected — Go 未通过 Phase 4 下线门禁`，`fastapi/` 继续作为在维护实现；不得用“先删再补”推进。

### 许可证收口与第三方代码

- 风险：根目录 GPL-2.0 改为 MIT 需要确认全仓没有外部 GPL 代码或与 GPL 不兼容的 vendored 资产；719 个提交为单一作者并不自动等于无第三方版权。
- 缓解：Phase 0 已完成审计：`frontend/` 衍生自 MIT 的 vue3-element-admin（已在 `frontend/LICENSE` 补回 PanJiaChen 与有来开源组织版权行）；SecLists 密码清单为 MIT，两份后端副本逐字节一致并在 `THIRD_PARTY_NOTICES` 记录 SHA-256；Geist/Geist Mono 字体为 SIL OFL-1.1；`backend/LICENSE` 保持原文不变；删除零引用旧图标与背景图后，以原创素材原地替换 logo/favicon、401/404 插图与默认头像；根 `LICENSE` 已替换为标准 MIT 并指向 `THIRD_PARTY_NOTICES`。
- 止损：发现无法重新许可的代码时，停止许可证收口，保留现状并在笔记中记录约束；不得在未确认的情况下发布 MIT 根许可证。

### 数据导入与切换

- 风险：`import-django` 在外键顺序、密码哈希、OIDC 身份或通知已读关系上出错，导致登录失败或权限错配。
- 缓解：导入前备份；按外键拓扑排序；使用稳定业务键幂等 upsert；导入后输出每表计数与校验和；在预发用真实数据副本演练并跑 Playwright 烟测。
- 止损：计数或校验和不一致时停止切换，保留 Django 为写主库，修复后重跑；不得带着已知数据差异进入 Phase 4。

### 性能与查询行为回归

- 风险：Go 重写后的查询计划、连接池与序列化路径与 FastAPI 不同，列表页或权限校验的 p95 可能退化。
- 缓解：以现有 `scripts/query_performance_probe.py` 与性能基线为参照，为登录、用户列表、角色列表、日志列表、通知列表建立 Go 侧基准；连接池与超时显式配置。
- 重访条件：任一关键端点 p95 超过基线 20% 且无法在 Phase 3 内收敛时，暂停 Phase 4，先做查询与索引优化；不得用缓存掩盖一致性缺陷。
