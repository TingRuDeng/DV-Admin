---
ai_summary:
  purpose: "定义 DV-Admin 仓库中代理执行任务的规则入口、分支约束和交付门禁。"
  read_when:
    - "开始任何会改动文件的任务前"
    - "判断分支、验证、文档同步或后端替代关系约束时"
  source_of_truth:
    - "AGENTS.md"
    - "docs/README.md"
    - "docs/AI_CONTEXT.md"
    - ".github/workflows/quality-gates.yml"
    - "frontend/.env.development"
    - "backend/dev.sh"
    - "go-backend/Makefile"
    - "scripts/validate_api_contracts.py"
    - "scripts/api_route_coverage_validation.py"
    - "scripts/validate_dependency_audit.py"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "python3 scripts/validate_api_contracts.py ."
    - "python3 -m py_compile scripts/validate_docs.py"
  stale_when:
    - "代理工作流、分支策略或质量门禁变化"
    - "默认端口、启动脚本、后端替代关系或文档入口变化"
    - "API 契约校验入口或关键端点路由覆盖规则变化"
---
# DV-Admin 代理工作指南

> 本文件是代理在此仓库工作的**单一权威规则入口**。所有工作流规则、启动检查和约束都在此定义。

## Purpose

定义代理在 DV-Admin 仓库执行任务时必须遵循的规则入口、分支隔离、验证门禁与文档同步要求。

## Source of truth

- `AGENTS.md`
- `docs/README.md`
- `docs/AI_CONTEXT.md`
- `.github/workflows/quality-gates.yml`
- `frontend/.env.development`
- `backend/dev.sh`
- `go-backend/Makefile`

## Key facts

- 会产生改动的任务默认不能直接在 `master` / `main` 分支开发。
- `backend/` 与 `go-backend/` 是面向同一前端的替代实现，不是上下游服务。
- 交付前需要按受影响技术栈执行最小充分验证，并同步相关文档。
- 共享 API 契约门禁覆盖响应包裹、分页、字段、前端字段、错误码、能力边界和关键端点 `method + path` 路由覆盖。
- 前端生产依赖审计阻断未豁免的 high/critical 公告；临时豁免必须限定公告、包、依赖路径和到期日期。
- 单文件 300 行保留为治理风险提示，不再作为独立拆分目标；优先处理契约缺口、能力漂移、安全配置、死代码、文档事实冲突和测试盲区。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `python3 scripts/validate_api_contracts.py .`
- quick: `python3 -m py_compile scripts/validate_docs.py`

## Stale when

- 分支策略、质量门禁、默认端口或启动脚本变化。
- 文档导航入口、后端替代关系或代理执行规则变化。
- API 契约校验入口或关键端点路由覆盖规则变化。

## 仓库概述

DV-Admin 是一个基于 RBAC 模型权限控制的中小型应用基础开发平台，采用前后端分离架构。

**核心组件：**
- **前端**：Vue 3 + TypeScript + Element Plus + Vite 8
- **后端实现 A（Django）**：Django 5.2 + DRF + JWT + Channels（WebSocket）
- **后端实现 B（Go）**：Go 1.24 + pgx/sqlc（异步，与 Django API 兼容）

**后端实现关系：**
- `backend/`（Django）与 `go-backend/`（Go）是面向同一业务域和同一前端的两套**替代实现**
- 日常开发、联调和部署通常**二选一**，不需要同时启动两套后端
- 为了保证前端可在两套实现之间切换，涉及对外 API / 数据契约的变更时仍需保持兼容

**默认账户：**
- `admin/123456` - 超级管理员
- `visitor/123456` - 访客用户

> 默认账户来自开发种子数据，仅用于本地初始化验证。前端登录/注册表单不会在生产或预发环境硬编码预填这些凭据；如需本地演示预填，应在 `frontend/.env.development` 显式配置 `VITE_LOGIN_DEFAULT_USERNAME` 与 `VITE_LOGIN_DEFAULT_PASSWORD`。

---

## 启动检查清单

在开始任何开发工作前，必须完成以下检查：

### 1. 环境准备

**前端环境：**
```bash
cd frontend
pnpm install          # 安装依赖
./dev.sh start       # 启动开发服务器（默认端口 9527）
```

**后端环境（Django）：**
```bash
cd backend
uv sync               # 安装依赖
cp .env.example .env.dev
./dev.sh start        # 启动开发服务器
```

**后端环境（Go）：**
```bash
cd go-backend
go mod download
go run ./cmd/server migrate   # 需要 DATABASE_URL
go run ./cmd/server seed      # 仅 APP_ENV=development/test
go run ./cmd/server serve     # 默认 0.0.0.0:8769
```

> Django 和 Go 是替代关系。开发环境通常只选择其中一种后端启动；除非你在做兼容性对比或双实现同步，否则不需要两套后端同时运行。

> 本地开发环境默认数据库通常为 SQLite。当前仓库的 Django 开发库通常位于 `backend/drf_admin/db.sqlite3`，代理在本地调试时可通过 SQLite MCP 连接该文件，但不要把本地 SQLite 的行为直接外推为生产 MySQL 行为。

### 2. 必读文件

根据任务类型，按顺序阅读：

| 任务类型 | 阅读顺序 |
|---------|---------|
| 前端开发 | `docs/README.md` → `frontend/src/` 目标模块 → 本文件 |
| 后端开发（Django） | `docs/README.md` → `backend/drf_admin/apps/` 目标模块 → 本文件 |
| 后端开发（Go） | `docs/README.md` → `go-backend/internal/modules/` 目标模块 → 本文件 |
| API 修改 | `docs/API_ENDPOINTS.md` → `docs/DATABASE_SCHEMA.md` → 目标代码 |
| 权限相关 | `docs/ARCHITECTURE.md` 权限章节 → `backend/drf_admin/apps/system/models.py` |

### 3. 验证环境

- [ ] 前端开发服务器正常运行（http://localhost:9527）
- [ ] 已选择的后端实现 API 服务正常运行（http://localhost:8769）
- [ ] 数据库连接正常
- [ ] 能够使用默认账户登录

---

## 工作流规则

### 代码修改规则

0. **分支 / 工作区隔离**
   - 任何会产生文件改动的任务，默认不得直接在 `master` / `main` 分支工作
   - 开始修改前，必须先检查当前分支；如果当前位于 `master` / `main`，应先创建非主分支或独立 `git worktree`
   - 分支前缀不强制，可遵循当前团队约定（如 `feature/*`、`fix/*`、`chore/*`、`codex/*`）
   - 多智能体并行工作时，优先为每个智能体分配独立 worktree，避免互相污染工作区
   - 远端受保护分支只能作为最终合并目标，不能作为日常直接修改分支

1. **API 契约不可随意变更**
   - 修改 API 路径、参数、响应格式前，必须检查前端调用点
   - 使用 `grep -r "api/xxx" frontend/src/` 搜索前端调用
   - Django 和 Go 是替代实现；只要变更影响共享对外契约，就必须保持两套实现的 API 兼容性

2. **数据库模型变更**
   - 修改模型后必须创建并执行迁移
   - Django：`uv run python manage.py makemigrations --env dev`
   - Go：更新 `go-backend/internal/db/migrations/` 中的 goose 迁移与 `go-backend/internal/db/sqlcgen/models.go`（或运行 `make sqlc`），并运行 `go test ./...` 与 `python3 scripts/validate_model_contracts.py .`
   - 生产部署必须通过一次性迁移服务或单例 Job 先运行 `/app/server migrate`，成功后再启动 `/app/server serve`；不得在应用进程内并发迁移
   - 首次接管迁移基线的既有 Go 数据库，必须先备份并核对 schema 后再执行显式迁移
   - Go 导入约束与迁移基线由 `scripts/model_go_validation.py` 对照 `internal/importdjango/`、`00001_init.sql` 与 `sqlcgen/models.go` 校验
   - 如通过 MCP 访问本地 SQLite 数据库进行排查，默认仅用于查询与验证；执行写操作前要明确当前连接的是哪套后端实现对应的本地库

3. **权限相关变更**
   - 修改权限逻辑前，必须阅读 `docs/ARCHITECTURE.md` 权限章节
   - 新增 API 必须考虑是否需要权限控制
   - 权限白名单在 `backend/drf_admin/settings.py` 的 `WHITE_LIST` 中

4. **前端状态管理**
   - 用户状态：`frontend/src/store/modules/user-store.ts`
   - 权限路由：`frontend/src/store/modules/permission-store.ts`

5. **治理优先级**
   - 后续可持续性治理优先级为：契约缺口、能力漂移、安全配置、死代码、文档事实冲突、测试盲区。
   - 单文件超过 300 行应触发职责和测试边界复核，但不得仅为压缩行数制造无业务价值的拆分。
   - 9-25 行兼容 shim 或再导出入口默认作为观察项保留；除非存在明确退场窗口或真实调用风险，不再继续为了行数拆分。

### 测试规则

本仓库以 `.github/workflows/quality-gates.yml` 为合并前强制门禁。

**前端测试：**
```bash
cd frontend
pnpm run quality       # 只读聚合质量检查 (lint:check + type-check + test:unit)
pnpm run build         # 构建检查（含类型检查）
pnpm run audit:prod    # 生产依赖安全审计（high/critical + 到期豁免门禁）
pnpm run lint:check    # 只读代码检查（eslint + prettier + stylelint）
pnpm run lint          # 本地自动修复（eslint --fix + prettier --write + stylelint --fix）
pnpm run test:unit     # 单元测试
```

**后端测试（Django）：**
Django 后端已接入可执行的 Ruff + pytest 门禁；当前全局仅 defer `E501`，`settings_test.py` 单文件保留 `F403/F405` 例外。
```bash
cd backend
uv sync --group dev
uv run ruff check .    # 代码风格检查
uv run pytest          # 运行测试
```

**后端测试（Go）：**
Go 后端门禁使用 `go vet`、`golangci-lint` v2、`go test -race` 与真实 PostgreSQL/Redis 集成测试。
```bash
cd go-backend
go vet ./...
go test -race -count=1 ./...
golangci-lint run
go test -tags=integration -race -count=1 ./internal/integration/...
```

### 提交规则

- 提交前必须运行 `pnpm run lint`（前端）或 `ruff check`（后端）
- 遵循 Conventional Commits 规范
- 前端使用 `pnpm run commit` 进行交互式提交

---

## 关键约束

### 不可随意修改的内容

1. **API 命名约定**
   - 后端使用蛇形命名（snake_case）
   - 前端使用驼峰命名（camelCase）
   - **自动转换由中间件处理**，不要手动转换
   - Django：`djangorestframework_camel_case.middleware.CamelCaseMiddleWare`
   - Go：响应格式统一为 `{code, message, data}`

2. **认证机制**
   - 使用 JWT 双 token 机制（access + refresh）
   - Go 默认 Access Token 30 分钟、Refresh Token 7 天过期（均可配置）
   - Django 默认 Access Token 30 分钟、Refresh Token 1 天过期（均可配置）
   - Token 存储在前端 `AuthStorage` 中
   - OIDC 单点登录（默认关闭）签发同一套本地 token；协议判断由 Django `oidc_policy.py` 与 Go `oidc_policy.go` 共同遵循 `tests/fixtures/oidc_policy_golden.json`（130 条向量），`tests/test_oidc_policy_contract.py` 校验 Django 向量与 Go Golden 测试

3. **RBAC 权限模型**
   - 用户 → 角色 → 权限 三层关系
   - 权限类型：CATALOG（目录）、MENU（菜单）、BUTTON（按钮）、EXTLINK（外链）
   - 权限标识格式：`模块:操作`（如 `system:user:add`）

4. **数据库表命名**
   - 表名前缀：`system_`（系统模块）、`oauth_`（认证模块）
   - 多对多关系表：`system_users_to_system_roles`

### 必须保持兼容的内容

1. **两个后端的 API 兼容性**
   - Django 和 Go 后端是替代实现，前端应可切换使用
   - 共享业务接口的 URL 路径、请求参数、响应格式必须保持一致

2. **前端 API 调用**
   - 所有 API 调用在 `frontend/src/api/` 目录下
   - 使用统一的 `httpRequest` 实例

---

## 常见任务指南

### 新增 API 端点

1. **Django 后端：**
   - 在 `backend/drf_admin/apps/` 对应模块的 `views/` 创建视图
   - 在 `urls.py` 注册路由
   - 如需权限控制，在 `permissions` 表添加记录

2. **Go 后端：**
   - 在 `go-backend/internal/modules/` 对应模块实现 handler
   - 通过 `httpapi.RouteRegistry` 注册路由元数据并同步 `go-backend/openapi.yaml`
   - 运行 `go test ./cmd/server` 与 `python3 scripts/validate_api_contracts.py .`

3. **前端调用：**
   - 在 `frontend/src/api/` 创建或更新 API 文件
   - 使用 `httpRequest` 发起请求

### 新增数据库模型

1. **Django：**
   - 在 `backend/drf_admin/apps/` 对应模块的 `models.py` 定义模型
   - 运行 `makemigrations` 和 `migrate`
   - 在 `admin.py` 注册管理界面（可选）

2. **Go：**
   - 在 `go-backend/internal/db/migrations/` 与 `go-backend/internal/db/sqlcgen/models.go` 更新模型
   - 同步 `internal/importdjango/` 导入约束并运行 `python3 scripts/validate_model_contracts.py .`

### 新增前端页面

1. 在 `frontend/src/views/` 创建页面组件
2. 在 `frontend/src/router/index.ts` 添加路由（或通过后端动态路由）
3. 如需权限控制，在后端添加菜单/权限记录

---

## 文档同步规则

当代码变更时，必须同步更新以下文档：

| 代码变更类型 | 必须更新的文档 |
|-------------|---------------|
| API 路径/参数变更 | `docs/API_ENDPOINTS.md` |
| 数据库模型变更 | `docs/DATABASE_SCHEMA.md` |
| 架构/流程变更 | `docs/ARCHITECTURE.md` |
| 发现新的陷阱 | `docs/KNOWN_PITFALLS.md` |
| 技术债务 | `docs/TECH_DEBT.md` |

**文档同步检查清单：** `docs/DOC_SYNC_CHECKLIST.md`

---

## 架构决策笔记（write-notes-like-deepseek）

- 非平凡改动（架构、跨后端/前后端契约、行为变更、流程工具链、测试策略、落盘/配置格式或重大方案取舍）按 `~/.agents/skills/write-notes-like-deepseek/SKILL.md` 在 `.agents/notes/` 新建或就地更新笔记；纯样式、格式化、常规 CRUD 或局部显式修复不建笔记。
- `.agents/notes/` 随代码改动同批提交（`.gitignore` 已放行）；若启用 `.trellis/`，`.trellis/tasks/` 管单次任务进度，`.agents/notes/` 只记跨任务长期决策与被否备选方案。
- 写/改笔记后用 Node 24 直跑校验（免 `npx tsx`）：`node ~/.agents/skills/write-notes-like-deepseek/scripts/verify-agent-note-tree.ts`、`node ~/.agents/skills/write-notes-like-deepseek/scripts/verify-agent-note-format.ts`、`node ~/.agents/skills/write-notes-like-deepseek/scripts/verify-archived-agent-notes.ts`。

---

## 紧急情况处理

### 数据库迁移失败

```bash
# Django
find ./ -type d -name "migrations"|grep -v "venv" |xargs rm -rf
uv run python manage.py makemigrations oauth system --env dev
uv run python manage.py migrate --env dev
```

### Token 失效

- 清除浏览器 localStorage
- 重新登录

### Redis 连接失败

- 非安全缓存可使用内存后备；登录限速必须使用 Redis，不可用返回 503。Go 生产令牌撤销不允许内存后备。
- 检查 Redis 服务状态：`redis-cli ping`

**最后更新：** 2026-09-06
**维护者：** DV-Admin Team
