---
ai_summary:
  purpose: "定义 DV-Admin 代码变更后的文档同步验收门禁。"
  read_when:
    - "准备提交或开 PR 前"
    - "评估某次改动是否需要更新文档时"
  source_of_truth:
    - "docs/DOC_SYNC_CHECKLIST.md"
    - "docs/README.md"
    - "docs/ADR-0001-FRONTEND-MODERNIZATION.md"
    - "docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md"
    - "AGENTS.md"
    - "scripts/validate_docs.py"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "python3 -m py_compile scripts/validate_docs.py"
  stale_when:
    - "文档体系新增、迁移或改名"
    - "文档校验脚本规则变化"
    - "PR 文档同步门禁变化"
    - "工具链主版本、前端壳层或架构决策同步责任变化"
---

# DV-Admin 文档同步检查清单

> 本文档定义代码变更时需要同步更新的文档。提交 PR 前请确保完成相关检查。

## Purpose

定义代码、配置、契约或架构变更后的文档同步检查入口，确保 PR 交付时能说明哪些文档已更新或为何无需更新。

## Source of truth

- `docs/DOC_SYNC_CHECKLIST.md`
- `docs/README.md`
- `docs/ADR-0001-FRONTEND-MODERNIZATION.md`
- `docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md`
- `AGENTS.md`
- `scripts/validate_docs.py`

## Key facts

- API、数据库模型、架构、权限、配置和技术债变更都需要评估文档影响。
- 若判断某次改动无文档影响，PR 描述必须写明理由。
- 结构、AI 索引和本地链接由 `scripts/validate_docs.py` 校验。
- 工具链主版本、前端壳层或重大前端架构变化必须同步 ADR、架构事实和实施 backlog。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `python3 -m py_compile scripts/validate_docs.py`

## Stale when

- 文档导航、权威边界或文档同步责任变化。
- `scripts/validate_docs.py` 的 authority doc contract 规则变化。
- PR 模板或质量门禁对文档同步的要求变化。
- 前端工具链、壳层、ADR 或 backlog 的同步责任变化。

## 目的

提供可执行的文档同步门禁，确保代码变更后文档事实与入口结构不漂移。

## 适合读者

- 提交 PR 的开发者
- 在任务收尾阶段做一致性验收的 AI 代理
- 代码审查者

## 一分钟摘要

- 代码改动后必须判断是否影响 API、模型、架构、坑点或技术债务文档。
- 如果判定“无文档影响”，必须在 PR 中给出理由。
- 除人工清单外，应运行 `python3 scripts/validate_docs.py` 做结构与链接校验。

## 权威边界

- 本文件负责“文档同步动作”，不替代具体业务文档事实。
- 具体内容更新仍应回到对应权威文档完成。

## 如何验证

- 提交前逐项勾选对应检查项，并在 PR 描述写明文档更新结果。
- 运行 `python3 scripts/validate_docs.py`，确保结构、AI 索引和本地链接校验通过。

---

## 检查清单使用方法

1. 根据代码变更类型，找到对应的检查项
2. 逐项检查是否需要更新文档
3. 在 PR 描述中说明文档更新情况
4. 如果确定"无文档影响"，请在 PR 中说明原因

---

## API 变更检查

### 新增 API

- [ ] 更新 `docs/API_ENDPOINTS.md`
  - [ ] 添加端点说明
  - [ ] 添加请求参数说明
  - [ ] 添加响应格式说明
  - [ ] 添加认证要求
- [ ] 检查是否需要更新 `docs/ARCHITECTURE.md`
  - [ ] 是否涉及新的认证流程？
  - [ ] 是否涉及新的权限模型？
- [ ] 检查是否需要更新前端 API 调用
  - [ ] 在 `frontend/src/api/` 添加调用方法

### 修改 API

- [ ] 更新 `docs/API_ENDPOINTS.md`
  - [ ] 更新请求参数说明
  - [ ] 更新响应格式说明
- [ ] 检查前端调用是否需要同步修改
  - [ ] 搜索调用点：`grep -r "api/xxx" frontend/src/`
- [ ] 如本次修改影响共享 API 契约，确认 Django 与 Go（`go-backend/` 与 `openapi.yaml`）都已同步

### 删除 API

- [ ] 更新 `docs/API_ENDPOINTS.md`
  - [ ] 移除相关端点说明
- [ ] 检查前端是否有调用
  - [ ] 移除前端调用代码
- [ ] 如该接口属于共享契约，确认两个后端都已删除

---

## 数据模型变更检查

### 新增模型

- [ ] 更新 `docs/DATABASE_SCHEMA.md`
  - [ ] 添加表结构说明
  - [ ] 添加字段定义
  - [ ] 添加关系说明
  - [ ] 添加索引说明
- [ ] 更新 `docs/ARCHITECTURE.md`
  - [ ] 更新 ER 图（如有）
  - [ ] 说明模型用途
- [ ] 创建数据库迁移
  - [ ] Django: `makemigrations` + `migrate`
  - [ ] Go: 更新模型定义

### 修改模型

- [ ] 更新 `docs/DATABASE_SCHEMA.md`
  - [ ] 更新字段定义
  - [ ] 更新索引说明
- [ ] 检查是否影响 API 响应
  - [ ] 更新序列化器/Schema
  - [ ] 更新 `docs/API_ENDPOINTS.md`
- [ ] 创建数据库迁移
- [ ] 检查数据迁移脚本是否需要

### 删除模型

- [ ] 更新 `docs/DATABASE_SCHEMA.md`
  - [ ] 移除相关说明
- [ ] 检查关联代码
  - [ ] 移除相关 API
  - [ ] 移除前端调用
- [ ] 创建数据库迁移

---

## 权限变更检查

### 新增权限

- [ ] 更新 `docs/ARCHITECTURE.md`
  - [ ] 说明权限用途
  - [ ] 说明权限标识格式
- [ ] 添加初始数据
  - [ ] 在 `init_data.json` 或迁移中添加
- [ ] 更新前端权限检查
  - [ ] 添加权限指令/组件

### 修改权限逻辑

- [ ] 更新 `docs/ARCHITECTURE.md`
  - [ ] 更新权限验证流程说明
- [ ] 检查所有使用该权限的代码
- [ ] 测试权限变更影响

---

## 架构变更检查

### 新增模块/组件

- [ ] 更新 `docs/ARCHITECTURE.md`
  - [ ] 添加模块说明
  - [ ] 更新架构图
  - [ ] 说明与其他模块的关系
- [ ] 添加模块级 README（如需要）

### 修改核心流程

- [ ] 更新 `docs/ARCHITECTURE.md`
  - [ ] 更新流程图
  - [ ] 更新说明文字
- [ ] 检查是否影响 `AGENTS.md`
  - [ ] 更新工作流规则
  - [ ] 更新约束条件

### 修改前端工具链、壳层或重大架构

- [ ] 更新或新增对应 ADR
  - [ ] 区分“当前事实”与“已接受但尚未实施的目标”
  - [ ] 记录候选方案、取舍、正负后果、兼容边界、回滚策略和停止条件
- [ ] 更新 `docs/ARCHITECTURE.md`
  - [ ] 同步当前技术栈与壳层/业务核心边界
  - [ ] 仅在代码合并后更新实际 Vite、Vue Router 等版本事实
- [ ] 更新 `docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md`
  - [ ] 记录实施阶段、状态、验收证据和继续/停止结论
  - [ ] 不另建重复 roadmap
- [ ] 更新 `docs/README.md` 与 `docs/AI_CONTEXT.md`
  - [ ] 登记决策文档和任务阅读路径
- [ ] 实际实施时同步模块事实
  - [ ] 更新 `frontend/package.json`、锁文件和 `frontend/README.md` 中实际变化的内容
  - [ ] 运行前端质量、构建、可访问性/性能 smoke 和两套真实后端 Playwright smoke

---

## 发现问题检查

### 发现新陷阱

- [ ] 更新 `docs/KNOWN_PITFALLS.md`
  - [ ] 添加问题描述
  - [ ] 添加解决方案
  - [ ] 添加预防措施

### 发现技术债务

- [ ] 更新 `docs/TECH_DEBT.md`
  - [ ] 添加债务记录
  - [ ] 标注优先级
  - [ ] 评估工作量
  - [ ] 制定解决方案

---

## 环境配置变更检查

### 新增配置项

- [ ] 更新 `AGENTS.md`
  - [ ] 更新启动检查清单
- [ ] 更新模块 README
  - [ ] 说明配置用途
  - [ ] 提供配置示例
- [ ] 更新 `.env.example`

### 修改依赖

- [ ] 更新模块 README
  - [ ] 更新依赖列表
  - [ ] 更新安装说明
- [ ] 检查是否影响 `AGENTS.md`
  - [ ] 更新环境准备说明
- [ ] 如涉及工具链主版本或壳层基础设施，检查对应 ADR 与 frontend backlog

---

## 快速检查表

| 变更类型 | 必须检查的文档 |
|---------|---------------|
| 新增/修改/删除 API | `API_ENDPOINTS.md` |
| 新增/修改/删除模型 | `DATABASE_SCHEMA.md` |
| 架构变更 | `ARCHITECTURE.md` |
| 工具链主版本/前端壳层/重大前端架构 | 对应 `ADR-*.md`, `ARCHITECTURE.md`, `archive/FRONTEND_OPTIMIZATION_BACKLOG.md`, `README.md`, `AI_CONTEXT.md` |
| 权限变更 | `ARCHITECTURE.md` |
| 发现陷阱 | `KNOWN_PITFALLS.md` |
| 发现债务 | `TECH_DEBT.md` |
| 配置变更 | `AGENTS.md`, 模块 README |

---

## PR 模板

```markdown
## 变更类型
- [ ] 新功能
- [ ] Bug 修复
- [ ] 重构
- [ ] 文档更新

## 文档同步检查
- [ ] 已更新 `docs/API_ENDPOINTS.md`（API 变更）
- [ ] 已更新 `docs/DATABASE_SCHEMA.md`（模型变更）
- [ ] 已更新 `docs/ARCHITECTURE.md`（架构变更）
- [ ] 已更新对应 ADR 与 `docs/archive/FRONTEND_OPTIMIZATION_BACKLOG.md`（架构决策或分阶段实施）
- [ ] 已更新 `docs/KNOWN_PITFALLS.md`（发现新陷阱）
- [ ] 已更新 `docs/TECH_DEBT.md`（发现新债务）
- [ ] 无文档影响（原因：______）

## 测试
- [ ] 已运行前端质量检查 `pnpm run quality`
- [ ] 已运行后端 (Django) 质量检查 `uv run ruff check .` 和 `uv run pytest`
- [ ] 已运行 Go 质量检查 `cd go-backend && go vet ./... && go test -race -count=1 ./... && golangci-lint run`
- [ ] 已运行 Go 集成测试 `cd go-backend && go test -tags=integration -race -count=1 ./internal/integration/...`
- [ ] 已运行文档结构校验 `python3 scripts/validate_docs.py`
- [ ] 已通过本地验证
```

---

## 文档更新流程

1. **确定变更类型** - 根据代码变更确定文档更新范围
2. **检查现有文档** - 阅读相关文档，确定更新位置
3. **更新文档** - 保持文档风格一致
4. **验证准确性** - 确保文档与代码一致
5. **提交变更** - 在 PR 中说明文档更新

---

## 文档风格指南

### 保持一致性

- 使用相同的术语
- 保持格式统一
- 遵循现有结构

### 保持准确性

- 描述实际行为，不是"应该怎样"
- 代码与文档冲突时，以代码为准
- 及时更新过时信息

### 保持简洁

- 避免重复
- 引用权威文档，不复制内容
- 使用表格和列表提高可读性

---

**最后更新：** 2026-09-01
**维护者：** DV-Admin Team
