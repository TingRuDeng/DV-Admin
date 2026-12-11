---
ai_summary:
  purpose: "说明 Django/FastAPI 核心数据模型、命名差异和迁移约束。"
  read_when:
    - "修改模型、schema、迁移或数据排查前"
    - "评估双后端模型差异时"
  source_of_truth:
    - "backend/drf_admin/apps/system/models.py"
    - "fastapi/app/db/models/system.py"
    - "fastapi/app/db/models/oauth.py"
    - "backend/drf_admin/apps/oauth/models.py"
    - "fastapi/app/db/migrations/0001_initial.py"
    - "fastapi/scripts/validate_migrations.py"
    - "backend/dev.sh"
    - "fastapi/scripts/dev.sh"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "git ls-files backend/drf_admin/apps/system/models.py fastapi/app/db/models/system.py"
  stale_when:
    - "模型字段、表名、索引或关系变化"
    - "迁移策略或开发数据库位置变化"
---

# DV-Admin 数据库模型文档

> 本文档记录核心模型概览和迁移边界，代码与迁移历史是真理之源。

## Purpose

汇总 Django/FastAPI 两套实现下的核心数据模型、命名差异和迁移约束。

## Source of truth

- `backend/drf_admin/apps/system/models.py`
- `fastapi/app/db/models/system.py`
- `fastapi/app/db/models/oauth.py`
- `fastapi/app/db/migrations/0001_initial.py`
- `fastapi/scripts/validate_migrations.py`
- `backend/dev.sh`
- `fastapi/scripts/dev.sh`

## Key facts

- 开发环境默认可使用 SQLite，生产推荐 PostgreSQL 16；MySQL 8 仍作为兼容目标，三者行为不能直接等同。
- Django 通过 `psycopg`（psycopg 3）连接 PostgreSQL，FastAPI 通过 Tortoise `asyncpg` 连接；SQLite 只作为本地零成本默认。
- Django 与 FastAPI 模型在历史迁移中可能存在局部命名差异。
- 模型事实以 ORM 源码和迁移历史为准；FastAPI 使用 Tortoise ORM 1.1.7 内置迁移能力。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `make -C fastapi migration-check`
- full: `make -C fastapi quality`

## Stale when

- ORM 模型、迁移入口或数据库策略变化。
- 本地开发库路径变化。

---

## 数据库配置

**支持的数据库：**
- SQLite（开发环境默认）
- PostgreSQL 16（生产环境推荐，`deploy/` 编排默认）
- MySQL 8.0+（兼容目标；旧 `fastapi/docker/docker-compose.yml` 仅供本地模板）

**生产配置约束：**
- Django 生产模式由进程环境变量提供 `DATABASE_URL`、`SECRET_KEY`、`ALLOWED_HOSTS`、`REDIS_HOST`、`REDIS_PORT`；缺项或 `DATABASE_URL` 指向 SQLite 时拒绝启动。
- Django 非 SQLite 连接默认 `CONN_MAX_AGE=60`，可通过 `DB_CONN_MAX_AGE` 覆写；SQLite 固定为 `0`。
- Django Gunicorn 生产部署默认 `GUNICORN_WORKERS=2`、`GUNICORN_THREADS=4`（不按宿主机核数自动放大）；因 `CONN_MAX_AGE>0` 时每线程独占 1 条持久数据库连接，调大并发前需确保 `GUNICORN_WORKERS × GUNICORN_THREADS` 低于数据库 `max_connections` 上限。
- FastAPI 接受 `postgres://`、`postgresql://`、`postgresql+asyncpg://`，内部归一为 `postgres://` 后交给 `asyncpg`，连接池键为 `min_size/max_size`；MySQL 使用 `minsize/maxsize`。
- `init_data.json` 含显式主键，PostgreSQL 导入后必须通过 `bootstrap_seed` 重排序列，避免后续新增记录主键冲突。

**开发环境说明：**
- 当前仓库本地 Django 开发库默认文件通常为 `backend/drf_admin/db.sqlite3`
- 代理/调试场景下可通过 SQLite MCP 直接连接该文件查看本地数据
- 这类 MCP 访问仅代表本地开发环境，不代表生产数据库类型、数据规模或 SQL 行为

**ORM：**
- Django：Django ORM
- FastAPI：Tortoise ORM

---

## 核心模型

> 字段表中同时列出 Django 与 FastAPI 不一致的物理字段名时，格式为 `Django 字段 / FastAPI 字段`。Django 基础时间字段真实物理列为 `create_time` / `update_time`；FastAPI ORM 内部使用 `created_at` / `updated_at`。共享业务资源对外 JSON 已统一为 `createTime` / `updateTime`；双后端操作日志模型按日志契约输出 `createdAt` / `updatedAt`。

### 用户模型 (Users)

**表名：** `system_users`

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| username | varchar(150) | 用户名 | Unique, Not Null |
| password | varchar(128) | 密码（加密） | Not Null |
| name | varchar(20) | 真实姓名 | |
| name_pinyin | varchar(255) | 姓名全拼，多音变体以空格分隔 | Not Null, Default: '' |
| name_pinyin_initials | varchar(128) | 姓名拼音首字母，多音变体以空格分隔 | Not Null, Default: '' |
| mobile | varchar(11) | 手机号 | Unique |
| email | varchar(254) | 邮箱 | |
| image | varchar(100) | 头像路径 | Default: 'avatar/default.png' |
| gender | int | 性别 | 0:保密, 1:男, 2:女 |
| is_active | int | 是否激活 | 0:禁用, 1:启用 |
| is_staff | boolean | 是否员工 | |
| is_superuser | boolean | 是否超级管理员 | |
| dept_id | int | 部门ID | FK → Departments |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**索引：**
- `username` (Unique)
- `mobile` (Unique)
- `is_active`
- `name_pinyin`、`name_pinyin_initials` 不建普通 B-tree 索引，搜索走 `icontains` 或 `LIKE` 扫描

**关系：**
- `roles`: Many-to-Many → Roles (through: `system_users_to_system_roles`)
- `dept`: Foreign Key → Departments

---

### 角色模型 (Roles)

**表名：** `system_roles`

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| name | varchar(32) | 角色名称 | Unique, Not Null |
| code | varchar(32) | 角色编码 | |
| status | int | 状态 | 0:禁用, 1:启用 |
| sort | int | 排序 | Default: 0 |
| is_default | int | 是否默认角色 | 0:否, 1:是 |
| data_scope | int | 数据权限范围 | 1:全部, 2:本人, 3:本部门, 4:本部门及以下, 5:自定义部门 |
| desc | varchar(50) | 描述 | |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**索引：**
- `name` (Unique)
- `code`
- `status`
- `is_default`
- `data_scope`

**关系：**
- `permissions`: Many-to-Many → Permissions
- `data_depts`: Many-to-Many → Departments (through: `system_roles_to_system_departments`)
- `users`: Many-to-Many → Users

---

### 权限模型 (Permissions)

**表名：** `system_permissions`

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| name | varchar(30) | 名称 | Not Null |
| type | varchar(8) | 权限类型 | CATALOG/MENU/BUTTON/EXTLINK |
| route_name | varchar(30) | 路由名 | |
| route_path | varchar(200) | 路由路径 | |
| component | varchar(200) | 组件路径 | |
| sort | int | 排序 | Default: 0 |
| visible | int | 是否可见 | 0:否, 1:是 |
| icon | varchar(30) | 图标 | |
| redirect | varchar(200) | 重定向 | |
| perm | varchar(200) | 权限标识 | |
| keepAlive / keep_alive | boolean | 是否缓存 | Django / FastAPI |
| alwaysShow / always_show | boolean | 是否一直显示 | Django / FastAPI |
| params | json | 参数 | Default: [] |
| desc | varchar(30) | 描述 | |
| parent_id | int | 父菜单ID | FK → Permissions |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**索引：**
- `type`
- `route_name`
- `visible`
- `(parent_id, sort)`

**关系：**
- `parent`: Self-Reference (树形结构)
- `children`: Self-Reference (反向)
- `roles`: Many-to-Many → Roles

---

### 部门模型 (Departments)

**表名：** `system_departments`

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| name | varchar(32) | 部门名称 | Not Null |
| status | int | 状态 | 0:禁用, 1:启用 |
| sort | int | 排序 | Default: 0 |
| parent_id | int | 父部门ID | FK → Departments |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**索引：**
- `status`
- `(parent_id, sort)`

**关系：**
- `parent`: Self-Reference (树形结构)
- `children`: Self-Reference (反向)
- `users`: One-to-Many → Users

---

### 通知公告模型 (Notices)

**表名：** `system_notices`

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| title | varchar(200) | 标题 | Not Null |
| content | text | 内容 | Not Null |
| type | int | 类型 | |
| level | varchar(10) | 级别 | Default: 'L' |
| target_type | int | 目标类型 | 1:全体, 2:指定 |
| target_user_ids | json | 目标用户ID列表 | Default: [] |
| publisher_id | int | 发布人ID | |
| publisher_name | varchar(50) | 发布人名称 | |
| publish_status | int | 发布状态 | 0:未发布, 1:已发布, -1:已撤回 |
| publish_time | datetime | 发布时间 | |
| revoke_time | datetime | 撤回时间 | |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**索引：**
- `publish_status`
- `publisher_id`
- `(publish_status, publish_time)`

---

### 通知已读记录 (NoticeReads)

**表名：** `system_notice_reads`

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| notice_id | int | 通知ID | FK → Notices |
| user_id | int | 用户ID | Not Null |
| read_time | datetime | 已读时间 | Auto |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**约束：**
- `UNIQUE(notice_id, user_id)`

**索引：**
- `user_id`

---

### 单点登录身份 (OidcIdentity，Django & FastAPI)

**表名：** `oauth_oidc_identities`

> 记录身份提供方账号（`issuer` + `subject`）与本地用户的绑定，不修改 `system_users`。Django 模型见 `backend/drf_admin/apps/oauth/models.py`（迁移 `apps/oauth/migrations/0001_initial.py`），FastAPI 见 `fastapi/app/db/models/oauth.py`（迁移 `0004_oidc_identities.py`）。只在首次登录时写入 `email`，之后仅更新 `last_login_at`。

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| issuer | varchar(255) | 身份提供方 issuer | Not Null |
| subject | varchar(255) | 身份提供方用户标识 `sub` | Not Null |
| user_id | int | 本地用户ID | FK → Users，级联删除 |
| email | varchar(254) | 首次登录时的邮箱 | 默认空串 |
| last_login_at | datetime | 最近一次单点登录时间 | Null |
| create_time / created_at | datetime | 创建时间 | Django / FastAPI |
| update_time / updated_at | datetime | 更新时间 | Django / FastAPI |

**约束：**
- `UNIQUE(issuer, subject)`

---

### 操作日志模型 (OperationLog，Django & FastAPI)

**表名：** `system_operation_log`

> 两套后端均实现 `OperationLog` 模型与写操作落库中间件。Django 模型见 `backend/drf_admin/apps/system/models_log.py`，FastAPI 见 `fastapi/app/db/models/system_log.py`。Django 该模型直接使用 `created_at/updated_at`（不复用 BaseModel 的 create_time/update_time），以对齐 FastAPI 与前端 `LogPageVO`；`/logs/page` 列表项字段集合由双后端字段契约 `logs_out` 锁定。

| 字段 | 类型 | 说明 | 约束 |
|------|------|------|------|
| id | int | 主键 | PK, Auto |
| user_id | int | 用户ID | |
| username | varchar(150) | 用户名 | |
| name | varchar(50) | 用户姓名 | |
| operation | varchar(100) | 操作描述 | |
| method | varchar(10) | 请求方法 | |
| path | varchar(500) | 请求路径 | |
| request_id | varchar(64) | 请求链路标识 | |
| object_type | varchar(100) | 业务对象类型，使用稳定业务命名 | |
| object_id | varchar(255) | 业务对象 ID，兼容整数/UUID/外部 ID | |
| query_params | text | 查询参数 | |
| request_context | json | 脱敏后的结构化请求上下文 | |
| request_body | text | 请求体 | |
| response_status | int | 响应状态码 | |
| response_body | text | 响应体 | |
| ip | varchar(50) | IP地址 | |
| browser | varchar(100) | 浏览器 | |
| os | varchar(100) | 操作系统 | |
| execution_time | int | 执行时间(毫秒) | |
| status | int | 状态 | 0:失败, 1:成功 |
| error_msg | text | 错误信息 | |
| created_at | datetime | 创建时间 | |
| updated_at | datetime | 更新时间 | |

**索引：**
- `user_id`
- `username`
- `status`
- `method`
- `request_id`
- `(object_type, object_id)`
- `(user_id, created_at)`
- `(status, created_at)`

---

## 关系表

### 用户-角色关联表

**表名：** `system_users_to_system_roles`

| 字段 | 类型 | 说明 |
|------|------|------|
| users_id | int | 用户ID |
| roles_id | int | 角色ID |

---

### 角色-权限关联表

**表名：** `system_roles_to_system_permissions`

| 字段 | 类型 | 说明 |
|------|------|------|
| roles_id | int | 角色ID |
| permissions_id | int | 权限ID |

---

### 角色-数据权限部门关联表

**表名：** `system_roles_to_system_departments`

| 字段 | 类型 | 说明 |
|------|------|------|
| roles_id | int | 角色ID |
| departments_id | int | 部门ID |

---

## 模型差异说明

Django 和 FastAPI 后端在历史迁移上曾存在差异；字典表已由 0009/0005 删除迁移清理，生产升级前需先备份数据库。


### Django Fixture 导入约束

FastAPI 的 Django fixture 导入入口为 `fastapi/app/db/import_django_data.py`。共享模型契约目录为 `scripts/model_contracts.py`，根目录校验入口为 `scripts/validate_model_contracts.py`。导入脚本负责把 Django fixture 中的模型名、字段名和关系映射到 Tortoise ORM 模型：

- `create_time/update_time` → `created_at/updated_at`
- `keepAlive/alwaysShow` → `keep_alive/always_show`
- `dict` → `dict_data`

导入必须 fail-fast：缺少 `backend/init_data.json`、单条模型导入失败、自关联外键更新失败、M2M 目标缺失时都必须抛出 `DjangoDataImportError`，禁止只打印错误后继续并误报成功。模型名、表名和字段映射调整时，必须同步更新共享模型契约目录、导入脚本和 FastAPI 导入测试。

---

## ER 图

```
┌──────────────┐
│   Users      │
│──────────────│
│ id           │──────┐
│ username     │      │
│ password     │      │
│ name         │      │
│ mobile       │      │
│ email        │      │
│ dept_id      │──┐   │
└──────────────┘  │   │
                  │   │
┌──────────────┐  │   │   ┌──────────────────────┐
│ Departments  │  │   │   │ users_to_roles       │
│──────────────│  │   │   │──────────────────────│
│ id           │◄─┘   │   │ users_id             │◄──┘
│ name         │      │   │ roles_id             │◄──────┐
│ parent_id    │      │   └──────────────────────┘       │
└──────────────┘      │                                  │
                      │   ┌──────────────────────┐       │
                      │   │ roles_to_permissions │       │
                      │   │──────────────────────│       │
                      │   │ roles_id             │◄──────┤
                      │   │ permissions_id       │◄──┐   │
                      │   └──────────────────────┘   │   │
                      │                              │   │
                      │   ┌──────────────┐           │   │
                      │   │ Permissions  │           │   │
                      │   │──────────────│           │   │
                      │   │ id           │◄──────────┘   │
                      │   │ name         │               │
                      │   │ type         │               │
                      │   │ route_path   │               │
                      │   │ perm         │               │
                      │   │ parent_id    │               │
                      │   └──────────────┘               │
                      │                                  │
                      │   ┌──────────────┐               │
                      └───│    Roles     │◄──────────────┘
                          │──────────────│
                          │ id           │
                          │ name         │
                          │ code         │
                          │ status       │
                          └──────────────┘
```

---

## 迁移命令

### Django

```bash
# 创建迁移文件
uv run python manage.py makemigrations oauth system --env dev

# 执行迁移
uv run python manage.py migrate --env dev

# 查看迁移状态
uv run python manage.py showmigrations --env dev

# Django 迁移链校验
python3 scripts/validate_django_migrations.py .
```

### 种子数据与 PostgreSQL 序列

```bash
# 空业务库导入；已有用户或权限记录时需显式 --force
uv run python manage.py bootstrap_seed --env dev

# 生产 Compose 的一次性初始化服务
docker compose --env-file deploy/.env.example \
  -f deploy/compose.production.yml -f deploy/compose.django.yml \
  --profile ops run --rm init-data
```

`bootstrap_seed` 只在空业务库或显式 `--force` 时导入 `backend/init_data.json`，避免重复覆盖管理员初始化数据。种子使用显式主键；PostgreSQL 分支在导入后调用 `connection.ops.sequence_reset_sql(no_style(), apps.get_models())` 重排序列，使后续新增记录从当前最大主键继续，而不是与既有行冲突。SQLite 分支跳过该步骤。

两端 pytest 默认使用 SQLite；显式设置 `TEST_DATABASE_URL` 后改用同一套测试用例连接真实数据库：

```bash
# Django（backend/）
TEST_DATABASE_URL='postgresql://user:password@127.0.0.1:5432/dv_admin' \
  uv run pytest drf_admin/apps/system drf_admin/apps/oauth

# FastAPI（fastapi/）
TEST_DATABASE_URL='postgresql://user:password@127.0.0.1:5432/dv_admin' \
DATABASE_URL='postgresql://user:password@127.0.0.1:5432/dv_admin' \
  uv run pytest tests/test_users.py tests/test_roles.py
```

### FastAPI

```bash
# 生成模型变更迁移
uv run python -m tortoise \
  -c app.db.migration_config.TORTOISE_ORM \
  makemigrations models

# 执行待应用迁移
uv run python -m tortoise \
  -c app.db.migration_config.TORTOISE_ORM \
  migrate

# 查看迁移历史
uv run python -m tortoise \
  -c app.db.migration_config.TORTOISE_ORM \
  history models

# 校验 SQLite 空库、0001→最新版本增量升级、既有库接管和模型漂移
make migration-check
```

`app/db/migrations/0001_initial.py` 是 FastAPI 当前 schema 的版本化基线。全新数据库直接执行 `migrate`；既有 FastAPI 数据库首次接管基线前必须完成备份和 schema 核对，确认与基线一致后仅执行一次 `migrate --fake`。不得在未核对旧表、旧字段或约束差异时伪造迁移历史。

开发启动流程仍可使用 `generate_schemas()` 创建缺失表，但它不会处理列重命名、删除、约束或索引演进，不能作为生产部署迁移方案。CI 同时验证 SQLite 空库、带既有数据的增量升级与基线接管路径，并在隔离的 PostgreSQL 16 与 MySQL 8 数据库验证空库和增量迁移。

Compose 部署通过一次性迁移服务在 PostgreSQL 16 上执行 `migrate`，成功后才启动 FastAPI；迁移服务不依赖 Redis，因此无 Redis 的离线迁移仍然可用。独立镜像或其他生产编排必须在 API rollout 前运行单例迁移 Job；禁止在多 Worker/多副本应用入口中并发执行迁移。迁移失败时保留旧应用版本，生产 schema 的恢复依赖发布前备份和显式迁移策略。

---

**最后更新：** 2026-07-28
**维护者：** DV-Admin Team
