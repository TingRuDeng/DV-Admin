# DV-Admin 代理启动提示词

> 复制以下内容到新的代理会话，快速启动开发工作。

---

## 启动提示词

```
我正在 DV-Admin 项目中工作。请按以下步骤开始：

1. 先检查当前分支；如果当前位于 master/main，先创建隔离 worktree 与非主分支，再开始任何文件修改
2. 阅读项目规则入口：AGENTS.md
3. 阅读文档导航：docs/README.md
4. 根据任务类型阅读相关文档：
   - 前端任务：frontend/README.md
   - 后端任务（Django）：backend/README.md
   - 后端任务（Go）：go-backend/openapi.yaml、docs/API_ENDPOINTS.md
   - API 修改：docs/API_ENDPOINTS.md
   - 数据模型：docs/DATABASE_SCHEMA.md

项目概述：
- 前端：Vue 3 + TypeScript + Element Plus
- 后端 A：Django 5.2 + DRF + JWT
- 后端 B：Go 1.24 + pgx/sqlc + PostgreSQL 16
- 两套后端是替代实现，日常开发/部署通常二选一
- 共享 API 契约需保持 Django / Go 兼容

开发种子账号：admin/123456、visitor/123456。登录页预填只由 `frontend/.env.development` 中的 `VITE_LOGIN_DEFAULT_USERNAME` / `VITE_LOGIN_DEFAULT_PASSWORD` 控制，生产和预发环境默认不预填。

请先阅读上述文档，然后告诉我你已准备好，我将描述具体任务。
```

---

## 快速任务提示词

### 前端开发任务

```
我需要在 DV-Admin 前端添加一个新功能。

任务描述：[具体描述]

请按以下步骤进行：
1. 如当前位于 master/main，先创建隔离 worktree 与非主分支
2. 阅读 AGENTS.md 了解工作规则
3. 阅读 docs/ARCHITECTURE.md 了解架构
4. 在 frontend/src/views/ 创建页面组件
5. 在 frontend/src/api/ 添加 API 调用
6. 确保代码通过 pnpm run lint 检查
```

### 后端开发任务（Django）

```
我需要在 DV-Admin Django 后端添加一个新 API。

任务描述：[具体描述]

请按以下步骤进行：
1. 如当前位于 master/main，先创建隔离 worktree 与非主分支
2. 阅读 AGENTS.md 了解工作规则
3. 阅读 docs/API_ENDPOINTS.md 了解现有 API
4. 在 backend/drf_admin/apps/ 对应模块添加代码
5. 如需修改模型，创建迁移文件
6. 确保 API 与 Go 后端共享契约兼容
```

### 后端开发任务（Go）

```
我需要在 DV-Admin Go 后端添加一个新 API。

任务描述：[具体描述]

请按以下步骤进行：
1. 如当前位于 master/main，先创建隔离 worktree 与非主分支
2. 阅读 AGENTS.md 了解工作规则
3. 阅读 docs/API_ENDPOINTS.md 与 go-backend/openapi.yaml 了解现有 API
4. 在 go-backend/internal/modules/ 对应模块实现 handler 与业务逻辑
5. 通过 go-backend/internal/platform/http/routes.go 的 RouteRegistry 注册路由，并同步 go-backend/openapi.yaml
6. 更新 Go 与 Django 的共享契约测试，确保 API 与 Django 后端兼容
7. 运行 cd go-backend && go vet ./... && go test -race -count=1 ./... && golangci-lint run
```

### Bug 修复任务

```
我在 DV-Admin 项目中遇到了一个 bug。

问题描述：[具体描述]
复现步骤：[步骤]
预期行为：[预期]
实际行为：[实际]

请按以下步骤进行：
1. 如当前任务会修改文件且当前位于 master/main，先创建隔离 worktree 与非主分支
2. 阅读 docs/KNOWN_PITFALLS.md 检查是否已知问题
3. 定位问题代码
4. 修复并测试
5. 如发现新陷阱，更新 KNOWN_PITFALLS.md
```

### API 修改任务

```
我需要修改 DV-Admin 的一个 API。

API 路径：[路径]
修改内容：[描述]

请按以下步骤进行：
1. 如当前位于 master/main，先创建隔离 worktree 与非主分支
2. 阅读 AGENTS.md 了解 API 契约约束
3. 阅读 docs/API_ENDPOINTS.md 了解现有 API
4. 搜索前端调用点：grep -r "api/xxx" frontend/src/
5. 同时修改 Django 和 Go 两个后端
6. 更新 docs/API_ENDPOINTS.md
```

---

## 注意事项

1. **代码是真理之源** - 文档仅供参考，以实际代码为准
2. **双后端兼容** - 修改 API 时需同时更新 Django 和 Go
3. **先隔离再修改** - 会产生文件改动的任务，默认先创建非主分支或独立 worktree
4. **命名转换** - 前端 camelCase，后端 snake_case，中间件自动处理
5. **文档同步** - 代码变更后更新相关文档

---

**最后更新：** 2026-12-18
**维护者：** DV-Admin Team
