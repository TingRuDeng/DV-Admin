---
ai_summary:
  purpose: "说明 DV-Admin 的系统架构边界、双后端替代关系和关键前端约定。"
  read_when:
    - "评估跨模块影响时"
    - "修改鉴权、路由、缓存、响应包裹或替代后端兼容逻辑时"
  source_of_truth:
    - "docs/ADR-0001-FRONTEND-MODERNIZATION.md"
    - "docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md"
    - "docs/ADR-0003-DOUBLE-COLUMN-LAYOUT.md"
    - "frontend/src/utils/route-meta.ts"
    - "frontend/src/utils/view-cache.ts"
    - "frontend/src/store/modules/tags-view-store.ts"
    - "backend/drf_admin/settings.py"
    - "backend/drf_admin/utils/middleware.py"
    - "backend/drf_admin/utils/request_id.py"
    - "backend/drf_admin/apps/oauth/access_revocation.py"
    - "backend/drf_admin/apps/oauth/authentication.py"
    - "backend/drf_admin/apps/system/views/health.py"
    - "backend/drf_admin/apps/oauth/oidc_policy.py"
    - "scripts/oidc_policy_golden.py"
    - "tests/fixtures/oidc_policy_golden.json"
    - "go-backend/internal/modules/oauth/oidc_policy.go"
    - "go-backend/cmd/server/main.go"
    - "go-backend/internal/modules/system/notice_stream.go"
    - "go-backend/internal/db/db.go"
    - "go-backend/internal/db/migrations/00001_init.sql"
    - "go-backend/internal/platform/http/envelope.go"
    - "frontend/src/composables/notice/useNoticeStream.ts"
    - "deploy/nginx/nginx.conf.template"
    - "scripts/api_contracts.py"
    - "scripts/api_route_coverage_validation.py"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "python3 scripts/validate_api_contracts.py ."
    - "git ls-files frontend/src/utils/route-meta.ts backend/drf_admin/settings.py go-backend/cmd/server/main.go"
  stale_when:
    - "前后端目录结构变化"
    - "响应包裹、鉴权、路由 meta 或缓存策略变化"
    - "Django/Go 替代关系变化"
    - "前端现代化 ADR 状态、工具链目标或壳层边界变化"
---

# DV-Admin 系统架构

> 本文档记录系统形态、模块边界、跨层数据流与关键中间件行为。

## Purpose

沉淀 DV-Admin 的系统形态、模块边界、跨层数据流与关键中间件行为。

## Source of truth

- `docs/ADR-0001-FRONTEND-MODERNIZATION.md`
- `frontend/src/utils/route-meta.ts`
- `frontend/src/utils/view-cache.ts`
- `frontend/src/store/modules/tags-view-store.ts`
- `backend/drf_admin/settings.py`
- `backend/drf_admin/utils/middleware.py`
- `backend/drf_admin/apps/oauth/access_revocation.py`
- `backend/drf_admin/apps/oauth/authentication.py`
- `scripts/oidc_policy_golden.py`
- `tests/fixtures/oidc_policy_golden.json`
- `go-backend/cmd/server/main.go`
- `go-backend/internal/db/db.go`
- `go-backend/internal/db/migrations/00001_init.sql`
- `go-backend/internal/platform/http/envelope.go`

## Key facts

- 前端为 Vue 3 + TypeScript + Element Plus + Vite 8。
- `backend/` 是 Django/DRF 实现，`go-backend/` 是 Go + PostgreSQL/sqlc 替代实现。
- 共享 API 或数据契约变化时，需要同时考虑两套后端兼容性。
- Django 与 Go 都提供健康检查能力；Django 请求链路会通过 `X-Request-ID` 串联响应和操作日志。
- 关键 API 端点不仅校验契约目录，还会静态校验 Django/Go 路由中是否存在对应 `method + path`。
- 所有实际业务路由再由两端独立的运行时枚举门禁核对 `scripts/api_runtime_route_contracts.py`：关键端点共享目录加显式共享/单端/兼容补充登记。递归进入新增路由模块，未登记、删除和方法漂移均失败；根静态校验不导入后端框架。
- Go 数据库结构使用 `go-backend/internal/db/migrations/00001_init.sql` 版本化迁移与 sqlc 生成模型；生产通过独立 `migrate` 服务执行。
- ADR-0001 的七个阶段已完成；当前技术栈是 Vite 8 和 Vue Router 5，统一壳层与三个代表页验收已保留，最终决定停止批量页面迁移。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `python3 scripts/validate_api_contracts.py .`
- full: `pnpm --dir frontend run quality`
- full: `cd go-backend && go vet ./... && go test -race -count=1 ./... && golangci-lint run`

## Stale when

- 中间件顺序或响应包裹协议变化。
- 路由 meta、KeepAlive 缓存键或 ProTable 页面契约变化。
- ADR-0001 状态、前端工具链目标、壳层/业务核心边界或停止条件变化。

---

## 架构概览

DV-Admin 采用前后端分离架构，支持两种后端实现（Django 和 Go），前端统一调用。
两套后端是**替代关系**：面向同一业务域和同一前端，日常运行或部署通常二选一，而不是并行协作的双后端集群。

```
┌─────────────────────────────────────────────────────────────┐
│                        前端应用                              │
│  Vue 3 + TypeScript + Element Plus + Vite 8                │
│  端口: 9527                                                  │
└─────────────────┬───────────────────────────┬───────────────┘
                  │                           │
                  │ HTTP/REST API             │ WebSocket
                  ▼                           ▼
┌─────────────────────────────┐ ┌─────────────────────────────┐
│   后端实现 A (Django)       │ │   后端实现 B (Go)      │
│  Django 5.2 + DRF + JWT     │ │  Go 1.24 + pgx/sqlc     │
│  Channels (WebSocket)       │ │  异步架构                    │
│  端口: 8769                 │ │  端口: 8769                 │
│  API 兼容层                 │ │  API 兼容层                 │
└─────────┬───────────────────┘ └─────────┬───────────────────┘
          │                               │
          ▼                               ▼
┌─────────────────────────────────────────────────────────────┐
│                     数据存储层                               │
│  ┌───────────────┐  ┌───────────────┐  ┌───────────────┐   │
│  │ PostgreSQL 16 │  │  Redis 7.x    │  │   SQLite      │   │
│  │   (生产环境)   │  │  (缓存/会话)  │  │  (开发环境)   │   │
│  └───────────────┘  └───────────────┘  └───────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

**运行关系：**
- 前端会接入其中一个后端实现
- Django 与 Go 不是同时为同一请求链路提供服务的上下游组件
- 维护两套实现的目的，是在不同技术栈下提供可切换的同等后端能力

---

## 核心组件

### 前端架构

**技术栈：**
- Vue 3 (Composition API + `<script setup>`)
- TypeScript 5.x
- Element Plus (UI 组件库)
- Vite 8 (构建工具)
- Pinia (状态管理)
- Vue Router 5 (路由)
- Axios (HTTP 客户端)
- UnoCSS (原子化 CSS)

**目录结构：**
```
frontend/src/
├── api/              # API 接口定义
├── assets/           # 静态资源
├── components/       # 公共组件
├── composables/      # 组合式函数
├── constants/        # 常量定义
├── directives/       # 自定义指令
├── enums/            # 枚举定义
├── lang/             # 国际化
├── layouts/          # 布局组件
├── plugins/          # 插件
├── router/           # 路由配置
├── store/            # 状态管理
├── styles/           # 样式文件
├── types/            # 类型定义
├── utils/            # 工具函数
└── views/            # 页面组件
```

**核心模块：**
- **认证模块**：`store/modules/user-store.ts`, `api/auth-api.ts`
- **权限模块**：`store/modules/permission-store.ts`, `directives/permission/`

`dictCode/pageNum/pageSize` 取齐结果后才缓存数组，保留 `label/value/tagType`。字典缓存键升级为
仍可缓存，格式异常的缓存条目会重新请求。真实浏览器门禁同时断言通知字典标签、颜色及无 `pageerror`。
- **布局模块**：`layouts/` (支持 left/top/mix 三种布局模式，以及 [ADR-0003](./ADR-0003-DOUBLE-COLUMN-LAYOUT.md) 新增的双列布局 double；双列布局在移动端退化为左侧布局，一级菜单逻辑与 mix 共用 `useTopMenuNavigation`)

**前端样式治理：**
- `frontend/src/styles` 采用分层结构：`tokens -> theme -> foundation -> skins -> pages`
- 路由页应优先组合 `PageShell`、`FilterPanel`、`DataPanel`，而不是在页面内重复拼接 `glass-panel` 或 `minimal-*` 视觉类
- 系统管理页统一采用 `PageShell.ff-management-page` + `ManagementToolbar` + `.ff-management-data > ProTable` 组合：`ManagementToolbar` 承载搜索、重置、页面主动作与“更多”溢出菜单，`ProTable` 只保留列选择工具，未传动作时表头整行收起，`.ff-management-data` 负责纵向撑满与表格滚动
- `UnoCSS` 主要用于布局和局部原子样式，共享视觉皮肤统一放在 `skins/*`
- 视觉系统按 [ADR-0002](./ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md) 采用现代精密工具风（Liquid Chrome 收敛版）：浅色 `#F4F5F8` / 深色 `#0B0D12` 画布、玻璃面板、自托管 Geist，以及单色微控件；默认预设 `#3370FF`，第二预设 `#5E6AD2`。虹彩色标 `--ff-iri-a/b/c` 由 `utils/theme.ts` 的 `generateIridescentStops` 按当前预设色在 `[-6°, 0°, +6°]` 内推导，在 settings-store 的主题监听里紧跟 `applyTheme` 写入；设置面板和 store 字段不变。
- 玻璃统一用 `foundation/_glass.scss` 的 `ff-glass` mixin，模糊画在 `::before` 上，避免宿主成为 fixed 后代的包含块；`backdrop-filter` 只允许出现在该 mixin 与 `skins/_popper.scss`，自定义光标和 WebGL 由 style-governance 测试禁止。
- 路由切换用 `AppMain` 的 `ff-route` 过渡（淡入加 8px 位移，离场只淡出），`prefers-reduced-motion` 下关闭；项目不再依赖 `animate.css`。
- 顶栏交互：`ThemeToggle` 用 View Transitions 从点击位置圆形扩散切换主题（不支持或减少动效时直接切）；用户下拉顶部是只读的用户卡片。页签栏右侧的工具区提供"刷新当前页"和"内容最大化"，最大化是 `appStore.contentMaximized`（不持久化），三种布局都只在根节点加 `is-content-maximized`，由 `skins/_chrome.scss` 收起侧栏和顶栏，Esc 退出。页签可拖拽排序（`vue-draggable-plus`，仅桌面端），固定页签不参与排序。
- 左侧布局收起时悬停侧栏会临时展开预览（`settingsStore.sidebarPeek`，默认开），预览状态只在组件内，侧栏浮在内容上方，主内容不重排，也不改写 `app-store` 持久化的展开状态。
- 全站图标（菜单、页签、面包屑、IconSelect 选择器与业务按钮）统一经 `AppIcon/icon-map.ts` 映射到 Phosphor 线性图标；已移除旧菜单前缀（`el-icon-*`、`i-svg:*`）兼容，Django 与 Go 两套后端种子图标和前端页面统一使用规范主名，`menu-icon-coverage.spec.ts` 要求种子菜单图标和页面里写死的图标名都有专属映射，避免回落成问号。
- 全局排版使用语义字号与控件高度令牌，不调整浏览器根字号：桌面端固定一套紧凑令牌，移动端（`max-width: 767px`）由同一令牌层抬高控件高度与正文可读性。Element Plus、共享皮肤和 Teleport 弹层读取 `:root` 上的同一套令牌；界面不提供密度切换，也不持久化密度偏好，因此不存在首屏密度跳变。`App.vue` 固定向 Element Plus 传 `ComponentSize.DEFAULT`，避免 `large` 把弹窗按钮撑大。
- 启动时不再全量注册 `@element-plus/icons-vue`，也不再依赖 `assets/icons` 的 `i-svg:` 图标；`IconSelect` 与演示页直接使用 `AppIcon` 分类目录。登录页、全局壳层和首页工作台的图标同样通过 `components/AppIcon` 统一管理，页面层不直接新增手绘 SVG 或表情符号。登录主页（含登录、注册与找回密码切换）与 OIDC 回调统一使用 `400px` 居中单栏玻璃卡片，不堆砌宣传描述文案；样式以 `.ff-login-page` 为根的全局 `styles/pages/_login.scss` 承载，这样才能改到 Element Plus 内部元素。
- 首页工作台由 `views/dashboard/components` 下的紧凑身份顶栏、四格指标、快捷入口/最近访问和待读通知组成，只从用户信息、权限路由和既有通知分页接口派生数据，不新增首页专用 API。
- 历史样式垫片 `frontend/src/styles/_minimal-saas.scss` 已全部退场；深色布局容器唯一保留的 WebKit 文字填充兜底已迁入 `theme/_dark.scss`，模板统一使用 `--ff-color-text-*` 语义 token，不再写 `text-slate-*` 等浅色专用工具类
- `components/CURD` 历史兼容层已删除；新页面/重构页面统一使用 `ProSearch`、`ProTable`、`ProFormDrawer`
- `ProTable` 支持受控模式与 `request(params)=>{list,total}` 请求驱动模式，对外分页参数统一为 `pageNum/pageSize`
- `ProTable` 支持可选的 `stickyHorizontalScrollbar`：仅当无固定高度、未启用原生滚动条且存在数据时，让横向滚动条吸底并自动开放 `scrollbar-tabindex=0` 供键盘聚焦；默认关闭，不影响既有页面
- 页面层（`src/views`）统一约束为 `ProTable(request)` 用法；受控模式仅作为组件层复用能力保留
- 系统页 `requestTableData` 统一通过 `utils/pro-table-request.ts`（`createPageRequest` / `createListRequest`）接入，避免重复手写分页映射

**前端路由与缓存约定：**
- 动态路由在进入前端 store 前，会先将后端返回的 `meta` 统一清洗为前端 `RouteMeta` 语义
- `RouteMeta` 当前统一字段至少包括：`title`、`icon`、`hidden`、`alwaysShow`、`affix`、`keepAlive`、`breadcrumb`、`activeMenu`、`cacheKey`、`cacheByQuery`、`cacheQueryKeys`、`perms`、`roles`、`layout`
- `TagsView` 负责访问标签管理，`cachedViews` 只存放稳定缓存键，不再直接以 `fullPath` 作为唯一缓存标识
- KeepAlive 默认优先使用 `meta.cacheKey`，其次使用无动态参数的 `route.name`；仅在动态参数页或未命名场景下回退到 `fullPath`
- 仅在显式声明 `cacheByQuery=true` 或 `cacheQueryKeys=['k1','k2']` 时，才会按 query 维度区分缓存实例，避免默认缓存膨胀
- 标签行为约定：刷新标签只清理当前标签缓存键；关闭左/右/其它/全部按标签对应缓存键同步删除，重定向刷新复用同一缓存键规则

**已接受的前端演进决策：**

- [ADR-0001](./ADR-0001-FRONTEND-MODERNIZATION.md) 已完成“保留 Vue 3 业务核心、分阶段升级工具链、限定壳层 PoC”的七阶段路线；当前源码和依赖为 Vite 8、Vue Router 5，壳层与用户管理、通知公告、个人中心验收成果继续保留。
- 保留边界包括 Element Plus、Pinia、后端动态菜单、手写路由、RouteMeta、KeepAlive/cacheKey、字典、WebSocket、JWT 刷新和 Pro 组件协议。
- Pure Admin 仅作为 Layout、Menu、TagsView、AppMain、主题和页面框架的 Element Plus 壳层参考；Vben 仅作为工程组织与交互参考，不复制其业务架构。
- Vite 已按“Vite 7 + `rolldown-vite` 验证 → Vite 8”两步迁移；Vue Router 5 也已在独立阶段升级，仍不引入文件路由。
- 壳层只包裹业务核心：它可以改变布局和视觉交互，不能修改 Django/Go 菜单字段、组件路径、共享 API 契约、store 或 ProTable/ProForm 协议。
- 当前壳层以 `--ff-shell-*` 语义 token 统一页面背景、导航表面、边界、文本、交互和尺寸；`left/top/mix` 共用现有 `useLayout` 与 store，移动端由语义化按钮、遮罩和抽屉承载，不新增状态协议。移动端 `top/mix` 隐藏顶部菜单，抽屉都展示完整菜单树（`permissionStore.routes`）；Logo 只显示图标时固定为收起宽度。
- `frontend/e2e/shell-layout.spec.ts` 固化三种布局、动态用户路由、TagsView、暗色主题及 `top/mix` 移动抽屉行为，并已纳入常规前端 smoke。
- `frontend/e2e/profile.spec.ts` 与用户/通知 smoke 固化三个代表页的响应式、权限和关键业务行为；无 API Mock 的真实后端 smoke 同时覆盖 Django/Go 下的共享页面流程和 RBAC 授权闭环。
- 阶段 7 已停止批量页面迁移：登录、错误、文档承载和 Demo 等特殊页保持各自语义，只在有具体缺陷或产品需求时逐页改进；重新启动多页批量迁移必须先通过新 ADR 授权。
- 七个串行阶段、阶段状态、性能预算和停止条件记录在已归档的 [FRONTEND_OPTIMIZATION_BACKLOG.md](./archive/FRONTEND_OPTIMIZATION_BACKLOG.md)。
- [ADR-0002](./ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md) 在 ADR-0001 的边界内替换视觉系统：只改 tokens、skins、壳层样式和登录页、首页工作台模板，不改菜单字段、组件路径、共享 API、store 或 Pro 组件协议。

---

### Django 后端架构

**技术栈：**
- Django 5.2
- Django REST Framework (DRF)
- djangorestframework-simplejwt (JWT 认证)
- django-cors-headers (跨域)
- django-filter (过滤)
- channels (WebSocket)
- django-redis (缓存)

**目录结构：**
```
backend/drf_admin/
├── apps/
│   ├── oauth/        # 认证模块
│   │   ├── views/    # 视图
│   │   ├── serializers/  # 序列化器
│   │   └── urls.py   # 路由
│   ├── system/       # 系统管理模块
│   │   ├── models.py # 数据模型
│   │   ├── views/
│   │   ├── serializers/
│   │   └── filters/  # 过滤器
│   └── information/  # 个人中心模块
├── common/           # 公共模块
├── utils/            # 工具函数
│   ├── middleware.py # 中间件
│   ├── permissions.py # 权限验证
│   └── exceptions.py # 异常处理
├── media/            # 媒体文件
└── settings.py       # 配置文件
```

**核心中间件（按顺序）：**
1. `CorsMiddleware` - CORS 跨域处理
2. `RequestIdMiddleware` - 注入 `X-Request-ID` 链路标识
3. `IpBlackListMiddleware` - IP 黑名单
4. `OperationLogMiddleware` - 操作日志
5. `ResponseMiddleware` - 响应格式化
6. `CamelCaseMiddleWare` - 驼峰/蛇形命名转换

**可观测性约定：**
- Django request id 来源优先级：复用请求头 `X-Request-ID`，缺失时生成新值。
- Django 响应头固定回写 `X-Request-ID`，操作日志同步输出 `RequestId` 字段。
- Django 与 Go 均提供 `OperationLog` 模型、写操作落库中间件和 `/api/v1/system/logs/*` 列表/详情/统计/删除接口。
- 两端操作日志只记录 POST/PUT/PATCH/DELETE 写请求，GET 不落库；落库失败不阻断主请求。请求体进入结构化运行日志或操作日志前都会先掩码敏感字段，无法解析的非 JSON 请求体不记录原文。
- 两端将响应头对应的 request id 持久化到 `OperationLog.request_id`；失败写请求额外采集脱敏、截断后的响应体，并从统一错误响应生成错误摘要，成功写请求不保存响应体。
- Django 与 Go 的日志权限码统一为 `system:logs:query` / `system:logs:delete`，`/logs/page` 与 `/logs/{id}` 字段由双后端字段契约 `logs_out` 锁定，并执行相同的数据范围与敏感字段脱敏规则。
- Request ID 可通过响应头、结构化运行日志和操作日志详情串联；日志分页支持 `requestId` 精确筛选。
- 审计对象采用“通用 CRUD 默认关联 + 非标准入口显式登记”的混合方案：对象类型使用稳定业务命名（如 `system.users`），对象 ID 统一按字符串保存，不根据 URL 或 ORM 表名猜测。
- `OperationLog.request_context` 保存脱敏后的路径参数、查询参数、请求体摘要、白名单 Header、文件元数据、变更字段、哈希和批量元数据，并受固定大小上限约束；可能携带请求体但缺少合法 `Content-Length` 时不读取整包，记录可观察的跳过状态；原文展示仍由 `system:logs:field:plain` 控制。
- Django 健康检查端点位于 `/health`、`/health/live`、`/health/ready`。
- Go 已有结构化日志、慢请求日志和 `/health` 探针，二者都可被部署探针直接调用。

---

### Go 后端架构

**技术栈：**
- Go 1.24 标准库 `net/http` + `chi` 路由
- pgx/v5 + sqlc（PostgreSQL）
- go-jose / golang-jwt（JWT/OIDC）
- PBKDF2-SHA256（与 Django 兼容）
- Redis（令牌撤销、限速、缓存、验证码）
- `log/slog` 结构化日志

**目录结构：**
```
go-backend/
├── cmd/server/       # serve / migrate / seed / healthcheck / import-django
├── openapi.yaml      # 权威 OpenAPI 3.0.3 业务契约
└── internal/
    ├── modules/{oauth,system,information,files}/
    ├── platform/{http,auth,audit,media}/
    └── db/{migrations,sqlcgen,queries}/
```

**核心特性：**
- 生产不挂载 Docs UI；权威规范为 `openapi.yaml`
- `RouteRegistry` 在注册 chi 路由时记录认证/权限/契约 key，供契约测试双向核对
- 健康检查 `/health`、`/health/live`、`/health/ready` 与 `healthcheck` 子命令
- 启动 fail-closed：生产弱配置与非 root 默认头像写入失败均拒绝启动
- 独立 `migrate` 命令只依赖 `DATABASE_URL`，不依赖 Redis

---

## 双后端契约治理

Django 与 Go 当前保留历史响应字段差异：Django 输出 `{code,msg,errors,data}`，Go 输出 `{code,message,data}`。前端请求层以 `code/data` 作为成功公共语义，并在错误分支兼容读取 `errors/msg/message`。

本仓库用以下可执行入口约束共享契约：

- `scripts/api_contracts.py`：跨后端响应与分页断言。
- `scripts/api_endpoint_contracts.py`：关键端点契约目录，锁定路径、方法、权限、分页和关键字段。
- `backend/drf_admin/utils/test_response_contract.py`：Django 响应包裹契约测试。
- `go-backend/cmd/server/openapi_routes_test.go`：Go 响应与分页契约测试。
- `backend/drf_admin/utils/runtime_api_contracts/`：通过 Django `APIClient` 执行共享端点目录中的真实路由。
- `go-backend/cmd/server/openapi_routes_test.go`：通过 `chi.Walk` 与 `RouteRegistry` 枚举真实路由，并与 `openapi.yaml`、关键端点目录做双向断言。
- `backend/drf_admin/utils/runtime_api_contracts/test_live_http_contract.py` 与 `go-backend/internal/integration/live_http_test.go`：分别启动真实 Django WSGI 与 Go `server serve` 监听端口，执行登录、资料、头像、密码、通知、RBAC 授权/撤权、用户生命周期和菜单写入闭环。
- `frontend/e2e/real-backend-smoke.spec.ts` 与 `frontend/playwright.real-backend.config.ts`：使用同一份无 API Mock 的真实浏览器流程，分别连接 Django 与 Go，覆盖登录、资料修改、头像上传、通知已读、角色权限变化，用户创建、编辑、显式密码重置、重新登录、禁用和删除，以及菜单与子权限的创建、授权、改名和删除。
- `.github/workflows/quality-gates.yml` 的 `real-backend-browser` 矩阵：在隔离数据库和临时上传目录中运行两套后端浏览器 smoke，不复用开发数据库或本地服务。
- `frontend/src/utils/__tests__/api-contract.test.ts`：前端兼容读取契约测试。
- `scripts/validate_api_contracts.py`：文档、脚本和测试入口一致性检查。

---

## 认证授权机制

### JWT 双 Token 机制

```
┌──────────┐                    ┌──────────┐
│  前端    │                    │  后端    │
└────┬─────┘                    └────┬─────┘
     │                               │
     │  1. 登录请求                   │
     │ ─────────────────────────────>│
     │                               │
     │  2. 返回 Access Token +       │
     │     Refresh Token             │
     │ <─────────────────────────────│
     │                               │
     │  3. 携带 Access Token         │
     │     访问 API                   │
     │ ─────────────────────────────>│
     │                               │
     │  4. Token 有效，返回数据       │
     │ <─────────────────────────────│
     │                               │
     │  5. Token 过期 (401)          │
     │ <─────────────────────────────│
     │                               │
     │  6. 使用 Refresh Token        │
     │     刷新 Access Token         │
     │ ─────────────────────────────>│
     │                               │
     │  7. 返回新的 Access Token     │
     │ <─────────────────────────────│
     │                               │
```

**Token 配置：**
- Go 默认：Access Token 1800 秒（30 分钟）、Refresh Token 604800 秒（7 天）；分别由 `ACCESS_TOKEN_EXPIRE_MINUTES` / `REFRESH_TOKEN_EXPIRE_DAYS` 覆盖。
- Django 默认：Access Token 1800 秒（30 分钟）、Refresh Token 86400 秒（1 天）；分别由 `JWT_ACCESS_TOKEN_LIFETIME`（分钟）/ `JWT_REFRESH_TOKEN_LIFETIME`（天）覆盖。
- 文档与 OpenAPI 示例仅展示默认值，不改变运行时签发有效期；两端刷新令牌默认差异仍然保留。
- 存储位置：前端 localStorage（支持"记住我"持久化）

**登录防刷：**
- Django 登录及 Go JSON/OAuth2 表单登录共用规则：账号 5 分钟内失败 5 次，冷却 5 分钟；同一 IP 每分钟最多 60 次尝试。
- Redis Lua 使用 Redis 服务端时间和滑动窗口原子计数，账号键经标准化及哈希后存储；被拒请求不延长冷却，成功只清空账号失败计数，不清空 IP 计数。第 5 次失败及冷却期间请求返回 HTTP 429，`Retry-After` 为向上取整的剩余秒数。窗口交界处的失败仍计入最近 5 分钟。
- 登录保护在所有环境均要求 Redis，不可用返回 HTTP 503，不启用不受限登录。开发启动前也需要启动 Redis；单元/HTTP/浏览器测试使用临时独立 Redis，无关闭限速的运行时开关。
- `TRUSTED_PROXY_IPS` 为逗号分隔的受信代理 IP/CIDR，默认空值忽略 `X-Forwarded-For`；从连接对端向左剥离受信代理。不要配置全网信任；Go 与 Django 均在应用层校验受信代理链。
- Django（`backend/drf_admin/apps/oauth/login_throttle_policy.py`）与 Go（`go-backend/internal/platform/auth/throttle.go`）遵循共享登录限流规则，并由测试校验行为一致；Redis 不可达时不返回认证成功。验证码既有交互保持不变，账号不会永久锁定。

**Token 刷新策略：**
- 前端自动检测 401 错误
- 使用 Refresh Token 无感刷新，每次成功刷新都轮换令牌并立即撤销旧令牌
- Go 通过 Redis 原子 `SET NX` 保证多实例部署下的单次消费；生产环境撤销状态的读写和刷新消费依赖 Redis，存储不可用时返回 HTTP 503，内存模式仅用于非生产单进程
- Go 刷新时校验用户级撤销标记，并把原会话时间 `session_iat` 传递到新令牌，避免旧会话通过轮换绕过改密撤销；旧令牌兼容使用 `iat`
- 原请求最多自动重试一次，重试后仍为 `40001` 时终止刷新链并跳转登录页
- 令牌失效时跳转登录页；刷新遇到 HTTP 503 时结束等待请求但保留本地登录信息，恢复后可重试。用户主动退出无论服务端成功与否都会清理本地状态，并在撤销未确认时提示
- Django 访问令牌撤销链：默认认证类为 `drf_admin.apps.oauth.authentication.RevocableJWTAuthentication`，在 SimpleJWT 完成令牌校验后查询 `dvadmin:access:revoked:{jti}`；登出在解析刷新令牌前调用 `revoke_access(request.auth)`，以 `SET key 1 EXAT exp` 写入撤销标记，已过期令牌跳过写入。Redis 不可用或连接配置错误统一转换为 `AccessRevocationUnavailable`（HTTP 503/503），不降级 LocMem、不返回放行；LocMem 模式仅由 `backend/drf_admin/settings_test.py` 显式开启，生产配置校验拒绝开启。

**新密码策略：**
- 默认 15-128 个 Unicode 字符，保留首尾空格，支持中文和长口令，不要求字母/数字/符号组合。两端可通过 `PASSWORD_MIN_LENGTH/PASSWORD_MAX_LENGTH` 收紧范围，必须满足 `15 <= min <= max <= 128`。
- 两套后端各自实现同一套密码策略规则，并打包逐字节一致的 SecLists 常见密码清单（`backend/drf_admin/utils/data/` 与 `go-backend/internal/platform/auth/data/`），固定来源提交 `689d972e93b071bb77c7a1b681a0081039b0f1fc`，保留 MIT 许可证、来源与 SHA-256。清单缺失或损坏时不允许新密码写入；标准化只用于拒绝清单匹配，不改变实际密码。
- 新建、导入、个人改密、管理员重置和兼容入口均执行服务端校验。`DEFAULT_PWD/DEFAULT_PASSWORD` 仍来自部署配置，不合规时拒绝写入；不自动替换真实配置，不批量修改旧密码。
- 登录后可读取 `GET /api/v1/information/password-policy` 的 `minLength/maxLength`，前端按 Unicode 码点计数，策略加载失败时不打开密码修改/重置流程；服务端负责最终常见密码判定。
- Django 与 Go 新哈希均使用 PBKDF2-SHA256、600,000 轮，且兼容旧 bcrypt/PBKDF2 验证（Go 实现见 `go-backend/internal/platform/auth/password.go`）；Django 当前生产哈希默认同为 600,000 轮。登录不追溯新强度要求，密码不做自动去空格。
- 参数错误响应不得包含密码输入值，重置完成不回显明文。共享初始密码的分发与旧弱密码仍是风险，不等价于激活流程或 MFA。

**OIDC 单点登录：**

```
登录页 ──POST /oauth/oidc/authorize/──▶ 后端生成 state、nonce、PKCE verifier、flowSecret
                                        Redis 存 {nonce, codeVerifier, sha256(flowSecret)}，600 秒
   ◀── {authorizationUrl, state, flowSecret}   前端把 state、flowSecret、跳转地址存 sessionStorage
   ──浏览器跳转身份提供方──▶ 用户登录
IdP ──302 /oidc/callback?code&state[&iss]──▶ 回调页先清掉地址栏里的 code，再核对 state
   ──POST /oauth/oidc/login/ {authorizationCode, state, flowSecret, iss?}──▶
      原子取出并删除 state → 比对 flowSecret 哈希 → 核对 iss → 授权码 + verifier 换 ID Token
      → 校验签名与 claims → 解析或开通本地账号 → 签发与密码登录相同的本地 JWT
```

- 协议判断以 `tests/fixtures/oidc_policy_golden.json` 的 130 条向量为准：Django 通过 `scripts/oidc_policy_golden.py` 执行，Go 通过 `go-backend/internal/modules/oauth/oidc_policy_golden_test.go` 执行；`tests/test_oidc_policy_contract.py` 校验两边入口存在且 Go Golden 测试通过。HTTP、Redis 和数据库各自实现：Django 用 `requests`，Go 用 `net/http`，均 5 秒超时、不跟随重定向；discovery 与 JWKS 进程内缓存 1 小时，遇到未知 `kid` 强制刷新一次。
- 协议判断同时受双轨契约约束：`tests/fixtures/oidc_policy_golden.json` 保存公开 JWK、预签名 JWT 与 130 条策略向量，Django 与 Go 测试分别冻结 `now` 执行同一组向量，覆盖策略函数、签名算法/JWKS/claims、必填字段边界、60 秒容差以及 `provider_failed`/`flow_invalid`/`unknown_signing_key` 三类错误。向量文件只含公开 JWK，私钥不落盘。
- `flowSecret` 只出现在发起方收到的响应体里：只拿到回调 URL（可能进入代理日志、Referer 或浏览器历史）无法兑换。前端 state 比对防止登录 CSRF，后端 state 一次性消费防止重放。
- ID Token 只接受 RS256/ES256/PS256 与 discovery 声明的交集，拒绝 `none` 和 HS*；discovery 的 `issuer` 必须与 `OIDC_ISSUER` 逐字符相等；回调带 `iss` 时必须一致，提供方声明支持 RFC 9207 时必须带。只走授权码流程且不使用 IdP 的 access token，因此不校验 `at_hash`/`c_hash`。
- 外部身份存 `oauth_oidc_identities`（`issuer`+`subject` 唯一），不改 `system_users`。首次登录顺序：已绑定身份 → 按已验证邮箱匹配唯一的非超级管理员（`OIDC_MATCH_EXISTING_BY_EMAIL`，默认关）→ 自动开通（`OIDC_AUTO_PROVISION`，默认开，可用 `OIDC_ALLOWED_EMAIL_DOMAINS` 限定已验证邮箱域名）→ 拒绝。自动开通的账号使用不可用密码并分配默认角色，只在创建时写入姓名和邮箱。
- 两个接口与密码登录共用按 IP 的限速桶；state 存储与限速都要求 Redis，不可用返回 503。生产环境启用时要求 issuer 与回调地址为 https 且配置完整，否则拒绝启动。
- 退出登录：身份提供方声明 `end_session_endpoint` 时，前端先通过 `GET /oauth/oidc/end-session/` 取到退出地址，完成本地退出后跳转过去结束 IdP 会话；不声明时只做本地退出。
- 这次不做：身份提供方组到角色的映射、管理员绑定和解绑身份的界面。

---

### RBAC 权限模型

```
┌──────────────┐       ┌──────────────┐       ┌──────────────┐
│     用户     │ ──N:M─│     角色     │ ──N:M─│     权限     │
│   (Users)    │       │   (Roles)    │       │(Permissions) │
└──────────────┘       └──────────────┘       └──────────────┘
       │                      │                      │
       │                      │                      │
       ▼                      ▼                      ▼
  用户信息               角色信息               权限信息
  - username             - name                 - name
  - name                 - code                 - type
  - mobile               - status               - route_name
  - roles[]              - permissions[]        - route_path
  - dept                 - is_default           - perm
                         - data_scope
                         - data_depts[]
                                                - parent
```

**权限类型：**
| 类型 | 说明 | 用途 |
|------|------|------|
| CATALOG | 根目录 | 菜单分组 |
| MENU | 菜单 | 页面路由 |
| BUTTON | 按钮 | 操作权限 |
| EXTLINK | 外链 | 外部链接 |

**权限标识格式：** `模块:资源:操作`
- 示例：`system:user:add`、`system:role:edit`

**前端权限职责边界：**
- `userInfo.perms` / `userInfo.roles` 是当前登录用户的“身份快照”，用于按钮与角色指令判定（`v-hasPerm` / `v-hasRole`）
- `RouteMeta.perms` / `RouteMeta.roles` 是路由级访问语义，只表达“该页面需要的权限/角色条件”
- 路由级语义与按钮级语义分层：页面准入看 `RouteMeta`，页面内细粒度操作看按钮权限指令
- 路由守卫会对 `to.matched` 链路逐级校验 `perms/roles`；校验失败统一跳转 `/403`

**权限验证流程：**
1. 用户登录后获取角色列表
2. 根据角色获取权限列表
3. 前端根据权限生成动态路由
4. API 请求时后端验证权限标识

**受限委派管理：**
- 普通管理员可以管理实际权限集合和数据范围内的角色，不比较 `sort` 或 `dataScope` 数值大小。角色的部门范围按目标用户部门解析，多角色按并集合并；停用角色不提供权限或数据范围。
- 用户创建、更新、自身角色变更、默认角色和导入必须满足授权子集；角色创建/修改/菜单分配/停用/删除同时检查旧权限、新权限及所有关联用户。已有角色影响到管理范围外用户时拒绝，交由超级管理员处理。全局默认角色的未来分配对象未知，其维护仅限超管。
- 两端在写事务内锁定并重新读取操作者、角色和关联用户；权限或关联写入失败整体回滚，导入的预期拒绝保持逐行结果。HTTP 写入口必须传入操作者；服务层 `None` 仅供可信离线内部调用。
- 授权所需的用户角色、角色权限和自定义部门关联在两端均使用锁定读取；Go 通过显式 SQL 查询保持 `SELECT ... FOR UPDATE` 语义。
- `scripts/verify_mysql_grants.py` 在独立 MySQL 8 实例内创建随机测试库，用 Django 真实写入口验证 `READ COMMITTED` / `REPEATABLE READ`，共 28 项（2 种隔离级别 × 14 个场景）。通过 `performance_schema.data_lock_waits` 确认独立连接确实等待，覆盖撤权先提交、授权先提交、旧快照下权限/角色关系/部门范围撤销，以及实际关联写入后的回滚；CI 有独立 Django MySQL 8 并发门禁。Go 后端的授权边界与锁顺序由真实 PostgreSQL 16 集成测试（`go-backend/internal/integration/`）覆盖。这不是所有权限写入组合无死锁的证明。
- 角色单删、批删和用户批删（含失败项重试）与更新统一先锁操作者，再锁目标对象；角色删除仍保留锁内保护和授权复核。MySQL 8 并发门禁覆盖 Django 的 28 项（两种隔离级别 × 14 个场景），包含普通管理员更新/删除交错、两个管理员交叉修改，以及实际标量/关联写入后触发 1213 死锁和 1205 锁超时的回滚验证。
- 多管理员交叉修改仍可能被 InnoDB 选中一个事务中止；失败向上返回，不自动重试，也不将批量失败项计为成功。当前 Django 直接数据库错误沿用 HTTP 507，Go 服务层抛出数据库异常；本轮未统一异常 HTTP 映射或引入全局串行锁。
- 受保护系统角色不能通过同时修改名称和编码移除保护。API 授权和敏感字段授权读取数据库有效权限，身份/菜单缓存只服务展示，不作为最终写入授权依据。

**权限缓存失效：**
- 角色权限、用户角色关系或已授权菜单/按钮发生变化后，必须清除受影响用户的权限缓存；Go 同时清除动态菜单缓存。
- Django 通过 `SystemConfig.ready()` 注册 `m2m_changed` 和权限对象 `pre_delete` 信号；后者处理级联删除关系表时不会触发 `m2m_changed` 的场景。
- Go 在 system 模块的角色授权/用户角色调整（`role_service.go`、`user_service.go`）与菜单写入口（`menu_service.go`）提交事务后，调用 `service.go` 的 `bumpUserVersions` / `bumpGlobalVersion`，经 `go-backend/internal/platform/auth/access_cache.go` 的 `AccessCache` 递增受影响用户版本或全局版本；旧权限/菜单缓存随版本键失效，Redis 异常时读取路径回查 PostgreSQL。
- 前端权限与动态路由是登录时快照；变更后重新登录会重新拉取菜单和用户权限。双后端真实浏览器 smoke 会验证授权后菜单/API 可用、菜单改名后标题刷新，以及删除后菜单消失且 API 返回 403。

**数据范围控制：**
- 角色包含 `dataScope` 与 `deptIds`，用于表达全部数据、本人数据、本部门、本部门及以下和自定义部门。
- 多角色用户的数据范围按并集合并；任一角色拥有全部数据时不追加数据范围过滤。
- 超级管理员默认拥有全部数据。
- 当前已在 Django 与 Go 的用户列表、详情、下拉选项、权限查询、状态更新、密码重置、单删/批删，以及操作日志列表、详情、趋势、统计、删除和清理路径强制应用数据范围过滤；Go 用户导入/导出也复用同一安全边界。前端表单只负责配置，不作为安全边界。
- 按 ID 查询或写入不可见对象时统一按不存在处理；用户、角色和通知的初次批量删除先预检全部目标是否存在且处于当前范围，预检失败整批拒绝且不产生删除。预检通过后，保护对象、已发布通知或单条执行异常可以逐条失败，成功项继续处理；失败项以稳定错误码和 `retryable` 标记返回，并通过专用端点逐条重试。
- 创建用户或显式变更用户部门时，目标部门必须处于操作者的数据范围；`SELF` 范围不产生可创建用户的目标部门。Go 角色 ID 必须完整解析，禁止静默忽略不存在项。
- 后台通知管理按通知 `publisher_id` 映射可见用户集合；列表和按 ID 后台管理动作均必须经过该范围过滤，Go 表单查询也使用同一规则。“我的通知”仍按接收人可见性判断，不复用后台管理数据范围。
- 个人通知接口（`/notices/my-page/`、`/notices/{id}/detail`、`/notices/read-all`）仅要求登录态，服务端按当前用户可见的已发布通知范围过滤；后台管理接口仍要求对应的 `system:notices:*` 权限。
- 两端用户范围使用数据库条件，日志/通知使用单列用户子查询，不把全量可见用户 ID 读入 Python；SELF/部门范围仍按 OR 并集。用户导入只预加载本文件引用的唯一字段、部门和角色，默认每批 500 项，保持原逐行结果和事务；重复提交依靠数据库唯一约束、保存点和 `skippedCount` 语义安全重试，不引入异步队列。万级测试、查询形态守卫及测量边界见 [PERFORMANCE_BASELINE.md](./PERFORMANCE_BASELINE.md)。

**字段读取控制：**
- 当前第二阶段已在 Django 与 Go 的用户输出和操作日志分页输出接入字段读取脱敏；第六阶段已覆盖通知 `targetUserIds` 输出；第七阶段已覆盖后台通知管理 `content` 输出。
- 用户敏感字段 `mobile/email` 默认保留字段但脱敏；拥有 `system:users:field:plain` 或 `is_superuser` 时返回原文。
- 操作日志敏感字段 `requestBody/responseBody/ip` 默认保留字段但脱敏；拥有 `system:logs:field:plain` 或 `is_superuser` 时返回原文。
- 通知目标用户字段 `targetUserIds` 默认保留字段但返回空数组；拥有 `system:notices:target:plain` 或 `is_superuser` 时返回原始目标用户 ID。
- 后台通知管理正文 `content` 默认保留字段但返回 `[已脱敏]`；拥有 `system:notices:content:plain` 或 `is_superuser` 时返回原文。“我的通知”正文始终返回原文，确保收件人可阅读通知内容。
- 字段读取控制只影响响应输出，不改变查询范围、写入校验和字段契约集合。
- 字段级权限码已纳入权限目录治理：运行时代码、Django 初始权限树和 Go 测试权限 fixture 必须通过 `scripts/field_permission_contracts.py` 保持一致。

**字段写入控制：**
- 当前第三阶段已在 Django 与 Go 的后台用户创建和更新路径接入字段写入拒绝；第四阶段已覆盖后台通知创建和更新路径的指定用户目标字段。
- 后台用户管理请求中显式写入非空 `mobile/email` 时，需要 `system:users:field:write` 或 `is_superuser`。
- 后台通知创建/更新请求中显式写入非空 `targetUserIds` 时，需要 `system:notices:target:write` 或 `is_superuser`。
- 字段写入控制不影响个人中心资料维护路径，不改变数据库字段和响应字段集合。

---

## 数据流向

### 请求数据流

```
前端请求 (camelCase)
    │
    ▼
┌─────────────────────────────────┐
│  Axios 拦截器                    │
│  - 添加 Authorization 头         │
│  - 自动添加 API 版本前缀         │
└─────────────────────────────────┘
    │
    ▼
┌─────────────────────────────────┐
│  Django 中间件                   │
│  - CamelCaseMiddleWare          │
│  - 将 camelCase 转为 snake_case  │
└─────────────────────────────────┘
    │
    ▼
┌─────────────────────────────────┐
│  DRF 视图                        │
│  - CamelCaseJSONParser          │
│  - CamelCaseFormParser          │
│  - CamelCaseMultiPartParser     │
└─────────────────────────────────┘
    │
    ▼
数据库操作 (snake_case)
```

### 响应数据流

```
数据库查询结果 (snake_case)
    │
    ▼
┌─────────────────────────────────┐
│  DRF 序列化器                    │
│  - 数据验证                      │
│  - 数据转换                      │
└─────────────────────────────────┘
    │
    ▼
┌─────────────────────────────────┐
│  DRF 渲染器                      │
│  - CamelCaseJSONRenderer        │
│  - 将 snake_case 转为 camelCase  │
└─────────────────────────────────┘
    │
    ▼
┌─────────────────────────────────┐
│  ResponseMiddleware             │
│  - 统一响应格式                  │
│  - {code, message, data}        │
└─────────────────────────────────┘
    │
    ▼
前端接收 (camelCase)
```

---

## WebSocket 支持

### Django Channels 配置

```python
# settings.py
CHANNEL_LAYERS = {
    'default': {
        'BACKEND': 'channels_redis.core.RedisChannelLayer',
        'CONFIG': {
            'hosts': ['redis://localhost:6379/4'],
        },
    },
}
```

### 前端 WebSocket 集成

```typescript
// composables/websocket/useStomp.ts
// 使用 STOMP 协议连接 WebSocket

// 功能：
// - 在线用户统计
// - 系统通知推送已由 Go SSE 流承担，通知组件不再订阅 STOMP
```

### 通知实时流（Go SSE）

- Go 在 `internal/modules/system/notice_stream.go` 提供 `GET /api/v1/system/notices/stream`，以 `text/event-stream` 推送 `notice.published`、`notice.revoked` 与 `stream.closed/auth_invalid`；Django 不注册该路由（DRF 内容协商也可能返回 `406`），前端对 `404/405/406/501` 静默停用实时流。
- 认证只接受 `Authorization: Bearer <accessToken>`，禁止 query token；心跳复核令牌，登出、改密、禁用或令牌失效后发送 `stream.closed` 并断开。每用户每实例最多 5 条连接，连接事件缓冲满时主动断开慢客户端。
- 发布/撤回仅在事务提交成功且状态真实变化后触发 `NoticeEventSink`；本地 hub 先分发，再经 Redis 频道 `dvadmin:notice-events:v1` 发布最小消息 `{source,kind,noticeId}`。跨实例消费时同 `source` 跳过，按 `noticeId` 回查 PostgreSQL 并按 `target_type=1/2` 过滤目标用户；Redis 发布失败只记录告警，不阻塞本地分发。
- 事件载荷保持最小化：发布只含 `id/title/type/publishTime`，撤回只含 `id`，不包含正文、目标用户或发布人信息。Nginx 在 `location /api/` 之前提供精确 SSE location，关闭 `proxy_buffering`/`proxy_cache` 并放宽读取超时。
- 前端 `useNoticeStream` 通过 `fetch` + `ReadableStream` 解析 SSE；`401`/`auth_invalid` 在令牌已刷新时最多重建一次，网络错误或 `429` 指数退避最多重试 3 次，重连成功或重试耗尽后刷新通知快照。

---

## 缓存策略

### Redis 缓存使用

| 缓存类型 | 用途 | 过期时间 | 清除时机 |
|---------|------|---------|---------|
| Session | 用户会话 | 浏览器关闭 | 登出时 |
| User Info | 用户信息 | 30 分钟 | 用户信息变更 |
| User Access | Django 用户权限；Go 用户权限与动态菜单 | 10 分钟 | 角色/用户关系或已授权菜单权限变更 |
| Token Blacklist | Token 黑名单 | Token 过期时间 | 自动过期 |

### 降级策略

当 Redis 不可用时：
- 非安全缓存可以使用进程内存后备；Django 未配置 Redis 时使用 `LocMemCache` 和 `InMemoryChannelLayer`
- 登录限速没有内存后备；必须恢复 Redis 后再登录
- Go 生产认证撤销状态不允许降级；不能把通用缓存的可用性策略用于安全状态
- 两端生产 `/health/ready` 要求数据库和 Redis 正常，缺失或故障返回 HTTP 503；`/health/live` 不访问这些依赖
- Nginx 原样转发后端探针状态，独立 `/nginx-health` 只代表代理本身存活；不得用其替代应用就绪检查

---

## 部署架构

### 开发环境

```
┌─────────────────┐
│  前端开发服务器  │  localhost:9527
│  (Vite Dev)     │
└────────┬────────┘
         │ 代理 /dev-api -> localhost:8769
         ▼
┌─────────────────┐
│  后端开发服务器  │  localhost:8769
│  (Django/Go)│
└────────┬────────┘
         │
    ┌────┴────┐
    ▼         ▼
┌───────┐ ┌───────┐
│SQLite │ │ Redis │
└───────┘ └───────┘
```

### 生产环境

```
┌─────────────────┐
│   Nginx 反向代理 │  :80/:443
└────────┬────────┘
         │
    ┌────┴────────────────┐
    │                     │
    ▼                     ▼
┌─────────┐         ┌─────────┐
│  前端    │         │  后端    │
│  静态文件 │         │  Gunicorn│
│  /usr/share/nginx/html │  :8769  │
└─────────┘         └────┬────┘
                         │
                    ┌────┴────┐
                    ▼         ▼
               ┌────────────┐ ┌────────┐
               │PostgreSQL16│ │ Redis  │
               └────────────┘ └────────┘
```

### 媒体与头像

头像输入由 Django（`backend/drf_admin/utils/avatar_validation.py` + Pillow）与 Go（`go-backend/internal/platform/media/avatar.go`）分别按同一安全预算校验：限制上传字节、真实格式、单边尺寸、帧数和累计像素；Django 先 `verify()` 再重新打开逐帧 `load()`，Go 执行等价的格式、尺寸、帧数与累计像素解码预算。
参考 [Pillow Image API](https://pillow.readthedocs.io/en/stable/reference/Image.html#PIL.Image.Image.verify)。验证通过才写文件，数据库失败时删除新文件并回滚头像标识，不删除原头像。该边界不等于普通附件深度扫描或病毒检测。

### Compose 模板

生产持久化使用 `deploy/compose.production.yml` 加且仅加一个 `compose.django.yml` / `compose.go.yml`。
`postgres:16-alpine` 与 `redis:7-alpine` 只加入内部网络，不发布宿主机端口；API 也不直接暴露端口，只由前端 Nginx 同源接入。
Nginx 镜像由 `deploy/frontend/Dockerfile` 多阶段构建：Node 24 构建 `frontend/dist`，Nginx 托管 SPA、`/api/`、`/ws/`、`/media/` 和健康探针。
Nginx 对入口 `/index.html` 返回 `Cache-Control: no-cache`；Vite 带 hash 的 `/js/`、`/css/`、`/fonts/`、`/img/` 产物长期 immutable 缓存，缺失时返回 404 而不是回退为 HTML 200。
前端生产配置 `VITE_APP_BASE_API=''`，浏览器直接请求 `/api/v1/...`；Nginx `proxy_pass http://api:8000;` 不带末尾斜杠，保留完整 API 前缀。
前端 Nginx 仅在 `TRUSTED_PROXY_CIDRS` 命中的上游代理网段采信 `X-Forwarded-Proto`，其他来源一律回退连接协议；后端仅在 `TRUSTED_PROXY_IPS` 命中的代理来源还原 `http/https`，否则 fail-closed。两端都按 `ALLOWED_HOSTS` 校验 Host，Go 使用严格 Host 中间件并在非法 Host 时返回 400，不依赖框架默认行为。

API 的 `/data/media` 为持久卷读写挂载，Nginx 同路径只读；Django `MEDIA_ROOT` 支持环境覆盖，开发默认不变。
旧文件不会自动移动，发布前按 [媒体部署与回退](MEDIA_DEPLOYMENT.md) 备份、复制和逐文件校验，保持现有 URL/相对标识与数据库不变。

生产后端镜像由 `backend/docker/Dockerfile` 和 `go-backend/Dockerfile` 构建；
`deploy/runtime-versions.json` 登记 Python 3.11/uv 与 Go builder/runtime 镜像真实摘要；Go 运行层采用 distroless 静态镜像、无 shell，以 UID/GID 10001 运行。
Django 的 `pyproject.toml`、`uv.lock`、README 和包数据参与 `uv sync --frozen --no-dev --no-editable`；Go 使用两阶段静态构建 `CGO_ENABLED=0` 二进制。
Django 通过非覆盖初始化脚本放置 `${MEDIA_ROOT}/avatar/default.png`；Go 通过 `//go:embed` 在启动时调用 `EnsureDefaultAvatar` 原子写入，写入失败则 fail-closed 终止启动；迁移与种子导入只由独立 Compose 服务执行。
Django 镜像提供现有 WSGI/Gunicorn 入口，不代表 Channels/WebSocket 的 ASGI 部署已验收。
参考 [uv 官方 Docker 指南](https://docs.astral.sh/uv/guides/integration/docker/)。

Django 生产迁移在临时 PostgreSQL 16 上以无 Redis 方式先执行 `migrate --env pro`，再由 `ops` profile 的一次性 `init-data` 服务执行 `bootstrap_seed --env pro`；该命令仅在空业务库或显式 `--force` 时导入 `backend/init_data.json`，并在 PostgreSQL 上重排自增序列。
`python3 scripts/verify_production_images.py --backend all` 实际构建 Django 与 Go 镜像，使用临时 PostgreSQL 16、媒体卷和独立 Redis，验证非 root、无源码/工具链、离线 Redis 下迁移、生产启动、Docker 探针、Redis 故障 503 与恢复、伪造 Host 400 以及生产弱配置 fail-closed 矩阵。
该测试还验证真实 Nginx SPA 回退、默认头像、上传/读取、只读挂载、`/api/v1/` 透传、伪造 `Host` 返回 400、伪造 `X-Forwarded-Proto` 被忽略，以及 API 容器替换后文件保留；不挂载开发库或真实媒体，不证明所有 PostgreSQL 锁组合或生产并发行为。镜像/数据库升级仍需独立发布验收。

仓库根目录提供 `compose.yaml` 作为本地容器化联调和预部署模板：

- `frontend` profile 启动 Vite 前端，默认连接宿主机 `8769` 后端端口。
- `django` profile 启动 Django 后端，使用 `deploy/env/django.compose.env` 生成容器内 `.env.compose`。
- `go` 覆盖文件提供一次性 `migrate`、`ops` profile 的 `seed` 与 `api` 服务，使用 `deploy/env/go.compose.env` 或生产 `deploy/.env` 注入配置。
- `mysql` 与 `redis` 是共享基础设施服务。

Django 与 Go 仍是替代关系；同一次 compose 运行应只选择 `django` 或 `go` 其中一个后端覆盖文件。

Go 应用通过 `service_completed_successfully` 等待 `migrate` 服务成功退出。迁移不得放入 API 启动入口；独立镜像、Kubernetes 或其他生产编排应使用单例迁移 Job，成功后再滚动发布 API。迁移失败时阻断发布并保留旧应用版本，数据库回滚必须依赖发布前备份和迁移自身的兼容策略，不能仅靠回滚镜像。

常用命令：

```bash
docker compose --profile frontend --profile django up
docker compose -f deploy/compose.production.yml -f deploy/compose.go.yml up -d --build
docker compose config
```

---

## 关键设计决策

### 1. 双后端替代式架构

**背景：** 项目同时维护 Django 和 Go 两个后端实现，服务同一套前端和业务能力

**决策：** 将两套后端视为可替代实现，保持共享 API 完全兼容，前端无需区分

**影响：**
- 运行和部署时通常只启用其中一种后端实现
- API 变更需同步两个后端
- 测试需覆盖两个后端
- 文档需标注两个后端的差异

### 2. 命名自动转换

**背景：** Python 使用 snake_case，JavaScript 使用 camelCase

**决策：** 通过中间件自动转换，代码中保持各自习惯

**影响：**
- 不要手动转换命名
- 中间件顺序很重要
- 日志中看到的是 snake_case

### 3. 动态路由

**背景：** 权限控制需要根据用户角色显示不同菜单

**决策：** 后端返回菜单数据，前端动态生成路由

**影响：**
- 前端路由配置只包含静态路由
- 权限变更需刷新页面
- 路由缓存策略需考虑

---

**最后更新：** 2026-09-01
**维护者：** DV-Admin Team
