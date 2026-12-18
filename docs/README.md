---
ai_summary:
  purpose: "为 DV-Admin 提供文档导航、权威边界和上下文包校验入口。"
  read_when:
    - "进入仓库后需要确定先读什么时"
    - "开始新任务前需要装配最小上下文时"
  source_of_truth:
    - "AGENTS.md"
    - "docs/AI_CONTEXT.md"
    - "docs/ARCHITECTURE.md"
    - "docs/ADR-0001-FRONTEND-MODERNIZATION.md"
    - "docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md"
    - "docs/ADR-0003-DOUBLE-COLUMN-LAYOUT.md"
    - "docs/API_ENDPOINTS.md"
    - "docs/DATABASE_SCHEMA.md"
    - "scripts/validate_docs.py"
    - "scripts/validate_api_contracts.py"
    - "scripts/api_route_coverage_validation.py"
    - "scripts/validate_dependency_audit.py"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "python3 scripts/validate_api_contracts.py ."
    - "python3 -m py_compile scripts/validate_docs.py"
  stale_when:
    - "文档入口新增、迁移或改名"
    - "上下文包校验规则变化"
    - "任务阅读路径或权威边界调整"
    - "架构决策文档新增、替代或状态变化"
---

# DV-Admin 文档导航

> 本文件是项目文档的单一导航入口，负责把任务路由到对应权威资料。

## Purpose

为人类维护者与 AI 代理提供统一文档入口，减少进入仓库时的上下文装配成本。

## Source of truth

- `AGENTS.md`
- `docs/AI_CONTEXT.md`
- `docs/ARCHITECTURE.md`
- `docs/ADR-0001-FRONTEND-MODERNIZATION.md`
- `docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md`
- `docs/ADR-0003-DOUBLE-COLUMN-LAYOUT.md`
- `docs/API_ENDPOINTS.md`
- `docs/DATABASE_SCHEMA.md`
- `scripts/validate_docs.py`

## Key facts

- 当前项目已有旧文档体系，本次按升级模式保留有效内容。
- `AGENTS.md` 是代理规则入口，`docs/AI_CONTEXT.md` 是短上下文地图。
- `backend/`（Django）与 `go-backend/`（Go）是同域替代实现，前端通常只连接其中一套。
- 关键 API 契约由 `scripts/validate_api_contracts.py` 校验，其中包含 `scripts/api_route_coverage_validation.py` 的 `method + path` 路由覆盖守卫。
- ADR-0001 的七阶段前端现代化路线已完成；当前保留 Vite 8、Vue Router 5、统一壳层与三个代表页成果，并停止批量页面迁移，完整证据在前端 backlog 跟踪。
- ADR-0002 在 ADR-0001 边界内把前端视觉替换为 Liquid Chrome（玻璃面板、预设色驱动的虹彩、系统光标、无 WebGL）。
- ADR-0003 在 left/top/mix 之外新增可选的双列布局，移动端退化为左侧布局。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `python3 scripts/validate_api_contracts.py .`
- quick: `python3 -m py_compile scripts/validate_docs.py`
- network: `pnpm --dir frontend run audit:prod`

## Stale when

- 新增或迁移文档入口。
- 质量门禁、端口、后端替代关系或上下文包规则变化。
- 架构决策状态、权威分类或实施跟踪入口变化。

---

## 文档结构总览

```
DV-Admin/
├── AGENTS.md                    # [权威] 代理工作规则入口
├── docs/
│   ├── README.md               # [本文件] 文档导航入口
│   ├── AI_CONTEXT.md           # [权威] AI 任务路由短索引
│   ├── ARCHITECTURE.md         # [权威] 系统架构设计
│   ├── ADR-0001-FRONTEND-MODERNIZATION.md # [权威-决策] 前端现代化决策
│   ├── ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md # [权威-决策] 前端视觉系统决策
│   ├── ADR-0003-DOUBLE-COLUMN-LAYOUT.md # [权威-决策] 双列布局决策
│   ├── API_ENDPOINTS.md        # [权威-概览] API 契约核心概览
│   ├── DATABASE_SCHEMA.md      # [权威-概览] 数据库模型核心概览
│   ├── KNOWN_PITFALLS.md       # [权威] 已知陷阱和常见错误
│   ├── MEDIA_DEPLOYMENT.md     # [权威-流程] 生产媒体卷、复制校验与回退
│   ├── PERFORMANCE_BASELINE.md # [权威-证据] 万级用户查询与导入基线
│   ├── TECH_DEBT.md            # [权威-跟踪] 技术债务记录
│   ├── AGENT_STARTER_PROMPT.md # [工具] 代理启动提示词
│   ├── DOC_SYNC_CHECKLIST.md   # [权威-流程] 文档同步检查清单
│   └── archive/                # [历史] 归档区边界与历史记录
│       ├── README.md
│       └── FRONTEND_OPTIMIZATION_BACKLOG.md # [历史] ADR-0001 实施证据
├── backend/
│   └── README.md               # [模块] Django 后端说明
├── go-backend/
│   ├── openapi.yaml            # [契约] Go 权威 OpenAPI 3.0.3 规范
│   └── Makefile                # [构建] Go 质量与迁移入口
├── scripts/
│   ├── validate_docs.py        # [校验] 文档结构与链接校验
│   ├── validate_api_contracts.py # [校验] API 契约入口
│   ├── api_runtime_route_contracts.py # [契约] 实际业务路由全量登记及比较
│   ├── api_route_coverage_validation.py # [校验] 关键端点 method/path 路由覆盖
│   ├── validate_dependency_audit.py # [校验] 前端生产依赖公告与临时豁免到期
│   ├── validate_model_contracts.py # [校验] 共享模型契约
│   └── validate_django_migrations.py # [校验] Django 迁移链跟踪
└── frontend/
    └── README.md               # [模块] 前端说明
```

**后端实现说明：**
- `backend/`（Django）与 `go-backend/`（Go）是同一产品后端的两套替代实现
- 日常开发和部署通常二选一，不要求同时运行
- 涉及共享 API / 数据契约时，仍需同步维护两套实现的兼容性

---

## 开发环境服务启动与使用

### 服务角色与默认地址

| 服务 | 默认地址 | 说明 |
|------|----------|------|
| 前端开发服务器 | `http://localhost:9527` | Vite 开发服务器，浏览器访问入口 |
| Django 后端 | `http://localhost:8769` | `backend/` 实现，日常开发二选一 |
| Go 后端 | `http://localhost:8769` | `go-backend/` 实现，日常开发二选一 |

- 前端当前会将 `/dev-api` 代理到 `http://127.0.0.1:8769`
- Django 与 Go 默认端口相同，因此本地联调通常只启动其中一个
- 如果你需要切换后端实现，先停止当前后端，或显式修改其中一套后端端口并同步前端配置

### 推荐启动顺序

```text
1. 先确定本次联调使用 Django 还是 Go
2. 启动选中的后端实现，并确认 http://localhost:8769 可访问
3. 启动前端开发服务器，打开 http://localhost:9527
4. 使用开发种子账号登录验证；登录页预填仅由 `frontend/.env.development` 中的 `VITE_LOGIN_DEFAULT_USERNAME` / `VITE_LOGIN_DEFAULT_PASSWORD` 控制
5. 如需切换后端实现，先停掉当前后端再切换
```

### 快速启动命令

**前端：**

```bash
cd frontend
pnpm install
pnpm run dev
```

**后端（Django）：**

```bash
cd backend
uv sync
cp .env.example .env.dev
uv run python manage.py migrate --env dev
uv run python manage.py loaddata init_data.json --env dev
uv run python manage.py runserver 0.0.0.0:8769 --env dev
```

**后端（Go）：**

```bash
cd go-backend
go mod download
export DATABASE_URL=postgresql://dv_admin:dv_admin_password@127.0.0.1:5432/dv_admin
export APP_ENV=development
export SECRET_KEY=compose-dev-change-me
export ALLOWED_HOSTS=localhost,127.0.0.1
go run ./cmd/server migrate
go run ./cmd/server seed
go run ./cmd/server serve
```

### 日常使用约定

- 前端开发时始终连接“当前选中的那一套后端实现”，不是同时连接 Django 和 Go
- 共享 API / 数据契约修改时，需要考虑两套后端实现的兼容性，但不代表本地联调要双开
- 如果后端端口不是 `8769`，请同步修改 [frontend/.env.development](../frontend/.env.development) 中的 `VITE_APP_API_URL`
- Django 本地开发库通常位于 `backend/drf_admin/db.sqlite3`；Go 后端使用 PostgreSQL（通过 `DATABASE_URL` 配置）
- 如需通过 MCP 查看本地开发数据，可为 SQLite MCP 指向该数据库文件；这类访问仅面向本地调试，不代表生产数据库类型或生产数据状态
- 更完整的启动细节分别见：
  - [AGENTS.md](../AGENTS.md)
  - [frontend/README.md](../frontend/README.md)
  - [backend/README.md](../backend/README.md)
  - [go-backend/openapi.yaml](../go-backend/openapi.yaml)

### SQLite MCP 示例

如需让支持 MCP 的客户端直接查看 Django 本地开发库，可使用类似配置：

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "npx",
      "args": [
        "-y",
        "mcp-sqlite",
        "backend/drf_admin/db.sqlite3"
      ]
    }
  }
}
```

- 上述配置连接的是 Django 本地开发数据库，不是生产库
- Go 后端遵循 `DATABASE_URL` 的 PostgreSQL 连接，不复用 Django 的 SQLite 文件
- 如果 MCP 客户端支持写操作，默认应以只读排查为主，谨慎执行写入

---

## 文档权威级别

| 级别 | 含义 | 示例 |
|------|------|------|
| **权威** | 规则、导航、架构与风险边界事实入口 | `AGENTS.md`, `docs/README.md`, `docs/AI_CONTEXT.md`, `docs/ARCHITECTURE.md`, `docs/KNOWN_PITFALLS.md` |
| **权威-决策** | 已接受的架构取舍、兼容边界、后果与停止条件 | `docs/ADR-0001-FRONTEND-MODERNIZATION.md`, `docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md`, `docs/ADR-0003-DOUBLE-COLUMN-LAYOUT.md` |
| **权威-概览** | 经过代码核验的核心概要，非全量清单 | `docs/API_ENDPOINTS.md`, `docs/DATABASE_SCHEMA.md` |
| **权威-跟踪** | 已确认且持续维护的治理事项 | `docs/TECH_DEBT.md` |
| **权威-流程** | 提交和交付阶段必须遵循的流程门禁 | `docs/DOC_SYNC_CHECKLIST.md` |
| **模块** | 模块级说明，模块内权威 | 各子目录 `README.md` |
| **历史** | 归档文档，仅供参考 | `docs/archive/`、`docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md` |

---

## 按任务类型的阅读路径

### 前端开发任务

```
1. AGENTS.md                    # 了解工作规则
2. docs/ARCHITECTURE.md         # 理解系统架构
3. frontend/README.md           # 前端模块说明
4. frontend/src/目标模块/        # 实际代码
5. docs/API_ENDPOINTS.md        # 查阅 API 接口
```

### 前端现代化任务

```
1. AGENTS.md                                   # 了解分支和交付门禁
2. docs/ARCHITECTURE.md                        # 核对当前架构事实
3. docs/ADR-0001-FRONTEND-MODERNIZATION.md     # 核对已接受决策与停止条件
   docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md # 改配色、玻璃、字体或动效时核对视觉约束
4. docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md # 核对历史阶段与验收项
5. frontend/package.json + frontend/vite.config.ts  # 核对实际依赖和配置
6. frontend/src/router/ + frontend/src/layouts/     # 核对路由与壳层实现
```

**说明：** ADR 描述目标，backlog 跟踪实施；只有阶段 PR 合并后，目标版本才成为当前架构事实。

### 后端开发任务（Django）

```
1. AGENTS.md                    # 了解工作规则
2. docs/ARCHITECTURE.md         # 理解系统架构
3. backend/README.md            # Django 模块说明
4. backend/drf_admin/apps/目标模块/ # 实际代码
5. docs/DATABASE_SCHEMA.md      # 查阅数据模型
```

**说明：** 仅在本次任务明确选择 Django 作为目标实现时进入这一路径。

### 后端开发任务（Go）

```
1. AGENTS.md                    # 了解工作规则
2. docs/ARCHITECTURE.md         # 理解系统架构
3. go-backend/openapi.yaml            # Go 权威 API 契约与模块边界
4. go-backend/internal/modules/目标模块/  # 实际代码
5. docs/DATABASE_SCHEMA.md      # 查阅数据模型
```

**说明：** 仅在本次任务明确选择 Go 作为目标实现时进入这一路径。

### API 修改任务

```
1. AGENTS.md                    # 了解 API 契约约束
2. docs/API_ENDPOINTS.md        # 查阅现有 API
3. docs/DATABASE_SCHEMA.md      # 理解数据模型
4. 搜索前端调用点                # grep -r "api/xxx" frontend/src/
5. 如新增或调整 Go 路由，更新 RouteRegistry 注册与 go-backend/openapi.yaml
6. 修改代码并测试
7. 更新 docs/API_ENDPOINTS.md   # 同步文档
8. 运行 python3 scripts/validate_api_contracts.py .
```

**说明：** 如果本次 API 修改影响共享对外契约，需要同时评估 Django 与 Go 两套替代实现。

### 权限相关任务

```
1. AGENTS.md                    # 了解权限约束
2. docs/ARCHITECTURE.md         # 权限章节
3. backend/drf_admin/apps/system/models.py  # 权限模型
4. frontend/src/store/modules/permission-store.ts  # 前端权限
```

### Bug 修复任务

```
1. AGENTS.md                    # 了解工作规则
2. docs/KNOWN_PITFALLS.md       # 检查是否已知问题
3. docs/TECH_DEBT.md            # 检查是否已记录
4. 定位问题代码
5. 修复并测试
6. 如发现新陷阱，更新 KNOWN_PITFALLS.md
```

---

## 文档用途详解

### AGENTS.md

**用途：** 代理工作规则的单一权威入口

**内容：**
- 启动检查清单
- 工作流规则
- 关键约束
- 常见任务指南
- 文档同步规则

**何时阅读：** 每次开始工作前

**何时更新：**
- 新增工作流规则
- 修改约束条件
- 调整启动流程

---

### ARCHITECTURE.md

**用途：** 系统架构设计的权威文档

**内容：**
- 整体架构图
- 前后端通信流程
- 认证授权机制
- RBAC 权限模型
- 数据流向

**何时阅读：**
- 新人入职
- 架构变更前
- 理解系统行为时

**何时更新：**
- 架构调整
- 新增核心模块
- 流程变更

---

### ADR-0001-FRONTEND-MODERNIZATION.md

**用途：** 前端现代化架构决策的权威记录

**内容：**
- 保留与不采用的方案
- Vite、Vue Router 和壳层的分阶段决策
- 业务核心兼容边界
- 正负后果、回滚策略和停止条件

**何时阅读：**
- 升级前端构建工具或路由主版本前
- 改造 Layout、Menu、TagsView、AppMain 或主题前
- 决定是否扩大前端重构范围时

**何时更新：**
- 决策状态或候选方案变化
- 兼容边界、回滚策略或停止条件变化
- 新 ADR 取代本决策

---

### ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md

**用途：** 前端 Liquid Chrome 视觉系统的权威决策记录

**内容：**
- 采用与否决的视觉效果
- token 分层与预设色推导虹彩的规则
- 玻璃 mixin 写法约束与性能边界

**何时阅读：**
- 修改配色、字体、玻璃面板、动效或主题预设色前
- 准备新增 `backdrop-filter` 或页面级视觉效果前

---

### ADR-0003-DOUBLE-COLUMN-LAYOUT.md

**用途：** 双列布局的权威决策记录

**内容：**
- 新增 `double` 布局的结构、交互和移动端退化规则
- mix 顶部菜单与双列图标栏共用的一级菜单逻辑

**何时阅读：**
- 修改布局模式、`LayoutMode` 或设置面板的布局选项前

**何时更新：**
- tokens、玻璃 mixin、虹彩推导或默认预设色变化
- 允许与禁止的效果清单变化

---

### API_ENDPOINTS.md

**用途：** API 端点参考文档

**内容：**
- 端点列表
- 请求/响应格式
- 认证要求
- 错误码说明

**何时阅读：**
- 前后端联调
- API 修改
- 接口对接

**何时更新：**
- 新增/修改/删除 API
- 修改响应格式
- 修改错误码

**注意：** 此文档应与代码保持同步，代码是真理之源

---

### DATABASE_SCHEMA.md

**用途：** 数据库模型参考文档

**内容：**
- 表结构说明
- 字段定义
- 关系图
- 索引说明

**何时阅读：**
- 数据模型修改
- 查询优化
- 数据迁移

**何时更新：**
- 新增/修改/删除表
- 修改字段
- 添加/删除索引

**注意：** 此文档应与代码保持同步，代码是真理之源

---

### KNOWN_PITFALLS.md

**用途：** 已知陷阱和常见错误记录

**内容：**
- 常见错误及解决方案
- 历史踩坑记录
- 兼容性问题
- 边界情况

**何时阅读：**
- 遇到问题时
- 修改相关代码前
- 代码审查时

**何时更新：**
- 发现新陷阱
- 解决历史问题
- 添加警告提示

---

### TECH_DEBT.md

**用途：** 技术债务跟踪

**内容：**
- 已知技术债务列表
- 优先级和影响范围
- 计划解决方案

**何时阅读：**
- 规划重构时
- 评估工作量时
- 技术决策时

**何时更新：**
- 发现新债务
- 解决债务
- 调整优先级

---

### AGENT_STARTER_PROMPT.md

**用途：** 新代理会话的启动提示词

**内容：**
- 快速启动指令
- 必读文件列表
- 基本工作流程

**何时使用：**
- 开启新的代理会话时
- 复制粘贴到新对话

---

### DOC_SYNC_CHECKLIST.md

**用途：** 文档同步检查清单

**内容：**
- 代码变更与文档更新对应关系
- 检查项列表
- 完成标准

**何时使用：**
- 完成代码修改后
- 提交 PR 前
- 发布前检查

---

## 文档维护原则

### 1. 代码是真理之源

- 文档描述代码行为，不定义行为
- 文档与代码冲突时，以代码为准，并修复文档
- 不要在文档中描述"应该怎样"，只描述"实际怎样"

### 2. 单一权威来源

- 每类信息只有一个权威文档
- 其他文档引用权威文档，不重复定义
- 避免信息分散导致不一致

### 3. 及时同步

- 代码变更时同步更新文档
- 使用 `DOC_SYNC_CHECKLIST.md` 检查
- 提交 PR 前确认文档已更新

### 4. 归档与清理

- 有长期背景价值的过时文档移入 `docs/archive/`
- 已被当前权威文档和 `tasks/todo.md` 摘要吸收的临时执行计划可删除
- 在归档文档中注明"已过时"

---

## 自动化潜力

以下文档适合未来自动化生成/更新：

| 文档 | 自动化方式 | 优先级 |
|------|-----------|--------|
| `API_ENDPOINTS.md` | 关键端点报告已由 `scripts/generate_api_contract_report.py` 生成；继续探索完整 OpenAPI/Swagger 生成 | 高 |
| `DATABASE_SCHEMA.md` | 从模型定义生成 | 中 |
| `TECH_DEBT.md` | 从代码注释/issue 提取 | 低 |

以下文档必须人工维护：

- `AGENTS.md` - 工作流规则
- `ARCHITECTURE.md` - 架构决策
- `ADR-*.md` - 已接受的架构取舍与后果
- `KNOWN_PITFALLS.md` - 陷阱记录

---

## 快速链接

- [代理工作规则](../AGENTS.md)
- [AI 上下文索引](./AI_CONTEXT.md)
- [系统架构](./ARCHITECTURE.md)
- [前端现代化 ADR](./ADR-0001-FRONTEND-MODERNIZATION.md)
- [前端视觉系统 ADR](./ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md)
- [双列布局 ADR](./ADR-0003-DOUBLE-COLUMN-LAYOUT.md)
- [前端优化 backlog（归档）](./archive/FRONTEND_OPTIMIZATION_BACKLOG.md)
- [API 端点](./API_ENDPOINTS.md)
- [数据库模型](./DATABASE_SCHEMA.md)
- [文档同步清单](./DOC_SYNC_CHECKLIST.md)
- [已知陷阱](./KNOWN_PITFALLS.md)
- [技术债务](./TECH_DEBT.md)
- [代理启动提示词](./AGENT_STARTER_PROMPT.md)
- [文档同步检查清单](./DOC_SYNC_CHECKLIST.md)

---

**最后更新：** 2026-09-25
**维护者：** DV-Admin Team
