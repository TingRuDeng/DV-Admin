---
ai_summary:
  purpose: "记录万级用户数据范围与导入预加载的基线、回归门禁和测量边界。"
  read_when:
    - "修改数据范围过滤或用户导入查询时"
  source_of_truth:
    - "go-backend/internal/modules/system/data_scope.go"
    - "go-backend/internal/modules/system/user_import_export.go"
    - "go-backend/internal/integration/system_phase2_scope_test.go"
    - "go-backend/internal/modules/system/phase3a_helpers_test.go"
    - "backend/drf_admin/apps/system/test_user_query_performance.py"
    - "scripts/query_performance_probe.py"
    - "tests/test_import_lookup_contract.py"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "python3 -m unittest discover -s tests -q"
  stale_when:
    - "数据范围查询、导入预加载、ORM/数据库版本或测试数据规模变化"
---

# 用户查询性能基线

## Purpose

避免数据范围把全量用户 ID 带入应用层，以及小批量导入扫描全库唯一字段。测试约束查询形态和正确结果，不设置机器相关耗时门槛。

## Source of truth

- `go-backend/internal/modules/system/data_scope.go`
- `go-backend/internal/modules/system/user_import_export.go`
- `go-backend/internal/integration/system_phase2_scope_test.go`
- `go-backend/internal/integration/system_phase3a_audit_logs_test.go`
- `go-backend/internal/integration/system_phase3a_notices_test.go`
- `go-backend/internal/integration/system_phase3a_users_excel_test.go`
- `go-backend/internal/modules/system/phase3a_helpers_test.go`
- `backend/drf_admin/apps/system/services/data_scope.py`
- `backend/drf_admin/apps/system/services/user_import_export.py`
- `backend/drf_admin/apps/system/test_user_query_performance.py`
- `scripts/query_performance_probe.py`
- `tests/test_import_lookup_contract.py`

## Key facts

- 2026-09-07，本机 macOS/SQLite 隔离测试库，10,000 用户、两个部门各 5,000 人。数据准备不计入测量，所有密码为不可登录测试占位符，无真实数据。
- 数据范围测量包含权限范围解析、count 和首屏 10 条；日志与通知各有范围内外一条。权限角色始终从数据库重新读取，不借性能优化恢复跨请求授权缓存。
- 导入测量仅覆盖预加载阶段：文件涉及 1,001 个用户名/手机号，并引用一个有效角色和部门；不包含文件传输、密码哈希、写入、授权图准备。旧代码无输入筛选，仍读入全库 10,000 条；新代码先遍历输入引用，再每批最多 500 项查询。
- 下表仅为 Django 侧单次实测证据，不是统计基准或生产容量承诺。内存为 tracemalloc 的 Python 峰值字节，不是进程 RSS 或数据库内存。

| 实现/场景 | 查询数 前→后 | 最大参数数 前→后 | 总参数数 前→后 | 耗时 ms 前→后 | Python 峰值 bytes 前→后 |
| --- | --- | --- | --- | --- | --- |
| Django 用户范围 | 5→4 | 5000→2 | 10004→5 | 38.76→5.77 | 1876759→64884 |
| Django 日志范围 | 5→4 | 5000→2 | 10004→5 | 38.28→8.11 | 1859760→47155 |
| Django 通知范围 | 5→4 | 5000→2 | 10004→5 | 40.79→7.26 | 1845063→33322 |
| Django 导入预加载 | 4→8 | 1→500 | 1→2005 | 19.54→20.75 | 2420905→450840 |

导入查询数增加是将无限全表预加载改为有界定向查询的成本；不宣称所有规模下耗时都下降。缓存的用户名/手机号分别从 10,000 降到 1,001。

- Go 侧使用 PostgreSQL 16 与 `pgx/v5`，数据范围由 `data_scope.go` 生成参数化谓词：部门范围使用 `dept_id = ANY($N::integer[])`，日志和通知通过按用户 ID 的子查询复用同一范围条件，不在应用层展开全量用户 ID 列表。
- Go 用户导入在 `user_import_export.go` 中收集引用键后按 `importQueryBatchSize = 500` 分批查询用户名、手机号、部门和角色，单文件最多 500 数据行；集成测试与 `tests/test_import_lookup_contract.py` 校验同构键收集、分批顺序和边界。
- Go 侧尚未在本文记录的相同数据规模上采集可复现的 PostgreSQL 16 实测耗时，因此不填写机器相关 Go 耗时数字；需要容量结论时应在目标 PostgreSQL 16 环境按上述数据规模和测量口径重新采集。

## 查询约束

- 用户直接用部门条件与 SELF 身份的 OR 并集过滤；日志/通知用单列用户子查询，不在应用层构造可见用户 ID 列表。空角色集合不给任何数据，停用角色不参与，ALL/超管语义不变。
- 导入采用工作表两遍流式读取，只保留引用集合；部门/角色/唯一字段按 500 项拆分查询，角色行锁仍在原事务内，顺序稳定。逐行错误、同文件重复检查、默认部门/角色及意外失败整体回滚不变。
- 运行时测试检查真实结果、SQL 子查询、参数量和查询数；纯规则测试锁定两端导入键收集与 500/500/1 分块契约。Go 动态范围谓词全部使用 `pgx` 参数绑定，不拼接外部输入。
- Django 使用 ORM `Subquery` 表达式；Go 动态数据范围谓词仅组装固定表别名、固定列条件与 `$N` 参数占位符，全部外部值通过 `pgx` 参数绑定，不拼接外部输入。参考 [Django Subquery](https://docs.djangoproject.com/en/4.2/ref/models/expressions/#subquery-expressions) 与 [pgx](https://github.com/jackc/pgx)。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `python3 -m unittest discover -s tests -q`

Django 性能用例在 `backend/` 执行：

```bash
cd backend
uv run pytest drf_admin/apps/system/test_user_query_performance.py -q -s
```

Go 侧规则与集成用例在 `go-backend/` 执行（集成测试需要可用的 PostgreSQL 16 与 Redis，并通过 `DATABASE_URL`、`REDIS_URL` 指定）：

```bash
cd go-backend
go test -race -count=1 ./internal/modules/system
go test -tags=integration -race -count=1 ./internal/integration/...
```

## Stale when

- ORM/数据库、测试数据分布、授权模型、导入模板或预加载策略变化时重测。
- 新增排序/筛选/关联或逐行序列化逻辑时，本阶段基线不代表完整接口性能。

## 剩余风险

没有新增索引、队列或迁移。PostgreSQL 16 的执行计划、并发写入锁和真实负载尚待目标部署测量；组织结构授权图仍需必要的部门元数据。超大组织的部门 ID 集合、导出全量输出、逐行哈希/授权/写入、完整列表字段权限查询仍可随数据增长，不以本次基线宣称整个系统性能问题已经解决。
