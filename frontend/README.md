## 项目简介

基于 Vue3、Vite8、TypeScript 和 Element-Plus 搭建的极简开箱即用企业级后台管理前端模板。

## 项目启动

> 开发与构建要求 Node.js `>=24.0.0`；项目通过 `packageManager` 固定使用 pnpm `11.21.0`。

- **快速开始（推荐使用脚本）**

```bash
# 切换目录
cd frontend

# 启动服务（后台运行，自动检测环境、安装依赖）
./dev.sh start

# 查看服务状态
./dev.sh status

# 停止服务
./dev.sh stop

# 重启服务
./dev.sh restart
```

- **手动启动**

```bash
# 切换目录
cd frontend

# 安装 pnpm
npm install pnpm -g

# 设置镜像源(可选)
pnpm config set registry https://registry.npmmirror.com

# 安装依赖
pnpm install

# 启动运行
pnpm run dev
```

## 本地联调说明

- 前端开发服务器默认运行在 `http://localhost:9527`
- 开发环境下，前端会将 `/dev-api` 代理到 `http://127.0.0.1:8769`
- 本地联调时，请在 Django `backend/` 和 Go `go-backend/` 两套后端实现中选择一套启动即可
- 如果你修改了后端端口，需要同步更新 [.env.development](.env.development) 中的 `VITE_APP_API_URL`
- 开发种子数据默认可用账户：
  - `admin/123456`
  - `visitor/123456`
- 登录/注册表单不会在生产或预发环境硬编码预填账号密码；本地演示预填由 [.env.development](.env.development) 中的 `VITE_LOGIN_DEFAULT_USERNAME` 与 `VITE_LOGIN_DEFAULT_PASSWORD` 显式控制

## 质量检查命令

```bash
# 代码检查（lint + prettier + stylelint）
pnpm run lint

# 类型检查
pnpm run type-check

# 单元测试
pnpm run test:unit

# 统一质量门禁（lint + type-check + test:unit）
pnpm run quality

# 生产依赖安全审计（阻断未豁免的 high/critical 公告）
pnpm run audit:prod

# 构建（包含类型检查）
pnpm run build

# 双后端真实浏览器 smoke（从仓库根目录运行其一；测试会启动隔离后端和 Vite）
(cd backend && RUN_REAL_BACKEND_PLAYWRIGHT=1 .venv/bin/pytest \
  drf_admin/utils/runtime_api_contracts/test_live_http_contract.py::DjangoLiveHttpContractTestCase::test_shared_frontend_flow_over_real_django_http)
(cd go-backend && RUN_REAL_BACKEND_PLAYWRIGHT=1 go test -tags=integration -count=1 -v ./internal/integration -run TestLiveHTTP)

# 代码提交（请在提交前先执行 pnpm run quality 检查代码是否符合规范）
pnpm run commit
```

真实后端 smoke 不拦截 API；同一份 Playwright 流程会分别连接 Django LiveServer 与
Go 真实 HTTP 服务，使用隔离数据库和临时上传目录。Go 用例需要可用的 PostgreSQL 16 与 Redis
环境（通过 `DATABASE_URL`、`REDIS_URL` 提供）。日常前端 Mock E2E 仍由
`pnpm run test:e2e:smoke` 执行。

`audit:prod` 会实时读取 pnpm 公告。临时豁免仅允许登记在
`dependency-audit-exemptions.json`，必须限定公告、包、依赖路径、责任人和到期日期；
到期豁免或同一公告出现新的依赖路径都会使门禁失败。


## 项目部署

生产推荐直接使用仓库根的 `deploy/` 编排：`deploy/frontend/Dockerfile` 在 Node 24 + pnpm 构建阶段生成 `dist`，运行阶段由 `nginx:alpine` 托管，并由 `deploy/nginx/render-nginx-conf.sh` 在启动前生成最终配置。

```bash
# 本地构建检查
pnpm run build

# 仓库根执行：Django 主用生产编排
docker compose --env-file deploy/.env.example \
  -f deploy/compose.production.yml -f deploy/compose.django.yml up -d --build
```

`frontend/.env.production` 使用同源直通：

```dotenv
VITE_APP_BASE_API=''
```

浏览器直接请求 `/api/v1/...`，Nginx 通过 Docker 内置 DNS（`resolver 127.0.0.11 valid=10s ipv6=off`）与变量 `$api_upstream` 动态解析 `api:8000`，以不带末尾斜杠的 `proxy_pass $api_upstream;` 原样转发。不要改成 `/api`，否则会拼出 `/api/api/v1/...`；旧的 `/prod-api/` 前缀已不再使用。

Nginx 模板同时托管 SPA 深链接、`/api/`、通知 SSE 流、`/media/` 和健康探针。仅 `TRUSTED_PROXY_CIDRS` 命中的上游代理网段可以覆盖 `X-Forwarded-Proto`，直连客户端的伪造协议头会被忽略。完整模板见 `deploy/nginx/nginx.conf.template`。
