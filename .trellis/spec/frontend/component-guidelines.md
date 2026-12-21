# Component Guidelines

> 前端组件复用、递归渲染与交互回归的约束。

---

## 组件复用

- 列表页统一复用 [ManagementToolbar](../../../frontend/src/components/ManagementToolbar/index.vue) + [ProTable](../../../frontend/src/components/ProTable/index.vue)：筛选文本输入自动防抖搜索（默认 280ms，带中文 IME 组合输入保护），空筛选时禁用重置；不要另写搜索/重置骨架。
- 表单抽屉复用 [ProFormDrawer](../../../frontend/src/components/ProFormDrawer/index.vue)，用明确的 props / emits / expose 契约，不复制交互骨架。
- 操作按钮的权限显隐（`v-hasPerm` / `hasPerm`）仅作体验层，列表与详情仍需后端权限和数据范围，隐藏不替代鉴权。

## 递归菜单与兼容性

- 递归菜单/树组件必须保持纯只读 `computed`，禁止在模板求值或渲染期改写 `ref`；参照 [MenuItem.vue](../../../frontend/src/layouts/components/Menu/components/MenuItem.vue)。
- 入口加载的正则不得使用负向后顾（`(?<!...)` / `(?<=...)`），以兼容 Safari <16.4；参照 [client-diagnostics.ts](../../../frontend/src/utils/client-diagnostics.ts)。

## 文案克制

- 页面与认证表单禁止堆砌宣传性简介、眉标、能力卖点列表和无信息量的欢迎副标题，仅保留防错、约束说明或明确动作引导的必要微文案。
