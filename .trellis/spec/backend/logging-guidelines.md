# Logging Guidelines

> 后端日志、审计与前端异常诊断的落盘边界。

---

## Django 审计与日志

- 写操作审计由 [middleware.py](../../../backend/drf_admin/utils/middleware.py) 的 `OperationLogMiddleware` 负责：仅 `/api/` 写方法持久化 `OperationLog`，请求/响应与查询参数脱敏并截断，按状态码分级记录；审计落库失败只记日志，不影响业务响应。
- 运行日志目标、轮转、`client_error` 日志器与限流速率配置在 [settings_helpers.py](../../../backend/drf_admin/settings_helpers.py)；日志文件存在不等于服务健康。

## Go 审计与日志

- 写操作审计由 [middleware.go](../../../go-backend/internal/platform/audit/middleware.go) 的 `audit.Middleware` 负责：写方法记录到 `Sink`，落库失败仅输出日志，不影响业务响应，并统一透传 `X-Request-ID`。

## 前端异常诊断上报

- 受控上报 `POST /api/v1/system/client-errors/`（Django 视图 [client_errors.py](../../../backend/drf_admin/apps/system/views/client_errors.py)，Go 实现 [client_errors.go](../../../go-backend/internal/modules/system/client_errors.go)）仅允许已登录用户，按用户 `30/min` 限流，请求字段白名单校验并对文本/路径/查询串做双端脱敏。
- 上报只写运行日志、不入业务表：Django 写 `client_error` 日志器（`CLIENT_ERROR` 单行 JSON），Go 用 `slog` 输出 `CLIENT_ERROR`；Django `OperationLogMiddleware` 与 Go `audit.Middleware` 均对该路径跳过操作日志落库并保留 `X-Request-ID`。
- 两端成功统一返回 HTTP `202` 标准信封；Go 限流存储异常显式返回 `503` 并记录限流不可用错误，不静默降级、不写 `CLIENT_ERROR` 诊断日志。
- 脱敏规则中 `Bearer` 先于普通键值规则执行，`code` / `state` 仅在 URL 查询串打码、不纳入自由文本键值脱敏；回归测试见 [test_client_errors.py](../../../backend/drf_admin/apps/system/test_client_errors.py)、[client_errors_test.go](../../../go-backend/internal/modules/system/client_errors_test.go)、[client_error_skip_test.go](../../../go-backend/internal/platform/audit/client_error_skip_test.go) 与 [client-diagnostics.spec.ts](../../../frontend/src/utils/__tests__/client-diagnostics.spec.ts)。
