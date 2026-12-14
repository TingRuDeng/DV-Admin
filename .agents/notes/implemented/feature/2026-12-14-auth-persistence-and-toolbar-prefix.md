# Agent Note: 登录态默认持久化与跨标签页登出同步

Status: implemented

## Problem

登录页的“记住我”默认为关闭，用户未做选择时访问令牌写入 `sessionStorage`，关闭标签页即退出登录，与默认体验预期不一致。另一个标签页登出或清空 `localStorage` 后，当前标签页的内存状态与路由仍停留在已登录页面，继续发起请求才被动失败。管理页筛选工具栏同时存在三处不一致：输入框用 placeholder 表达字段含义，下拉筛选在选中后无法区分字段，`el-form-item` 的 label 在行内布局里占用额外宽度。

## Decision

- `AuthStorage` 在 `AUTH_KEYS.REMEMBER_ME` 未写入时按 `true` 处理，`getAccessToken()`、`getRefreshToken()`、`getRememberMe()` 默认读取 `localStorage`。
- `setTokens(accessToken, refreshToken, rememberMe)` 在 `rememberMe === true` 写入 `localStorage` 后清空 `sessionStorage` 中同名令牌；`rememberMe === false` 继续写入 `sessionStorage` 并清空 `localStorage` 同名令牌。两种分支互为对称，残留存储不会在下次读取时被误用。
- `plugins/permission.ts` 导出 `setupAuthStorageSync()`，在 `setupPermission()` 内调用。监听器幂等绑定一次，只处理 `event.storageArea === window.localStorage` 的事件：`key === null` 或移除访问令牌时调用 `useUserStore().resetAllState({ clearStorage: false })`；当前路由不在模块级 `whiteList` 内时导航到 `/login?redirect=<当前 fullPath>`，在 `/login`、`/oidc/callback`、`/401`、`/403`、`/404` 时只清状态不跳转。
- `resetAllState()` 与 `resetUserState()` 接受可选 `{ clearStorage = true }`。默认值保持既有调用方行为：清理凭证、用户信息、动态路由、页签缓存与 WebSocket。`clearStorage: false` 时跳过 `AuthStorage.clearAuth()`，只清理当前标签页内存状态、重置路由与页签并关闭 WebSocket，共享 `localStorage` 中的令牌保持不变。跨标签页同步依赖存储事件的发起方已经删除令牌，接收方不再二次删除，因此不会覆盖其他标签页随后写入的新令牌。
- `LoginResult` 增加可选 `refreshExpiresIn?: number`，与双后端 5 字段响应对齐，现有 4 字段 mock 不受影响。
- 管理页筛选统一为“框内占位 + 条件短前缀”：新增 `hasFilterValue()`，`0` 与 `false` 视为已选；`_management.scss` 把 `.ff-management-toolbar .el-form-item__label` 视觉隐藏但保留 DOM 语义，下拉宽度统一为 140px，并新增 `.ff-management-toolbar__filter-prefix`，不使用下游专属类名。
- 关键字搜索图标统一使用本仓 `AppIcon name="search"`，不引入 `@element-plus/icons-vue` 的 `Search`。

## Alternatives considered

- **仅把默认值改成 `true`，不做跨标签页同步** — 改动更小，但其他标签页登出后本页仍显示已登录界面，用户只能等到请求失败才发现，属于真实可见的状态漂移。
- **在 `storage` 事件里只清理状态、不导航** — 状态与当前页面会短暂不一致，用户停留在已失效的页面继续操作；白名单判断已经避免登录页自我跳转，导航是更完整的终止动作。
- **保留 `sessionStorage` 优先级并在 `getAccessToken()` 中回退读取** — 会让两处存储的来源不确定，难以判断“当前是否真的持久登录”；采用对称清理后读取路径只有一条。
- **给每个筛选输入单独加前置文本而不是条件 `#prefix`** — 空状态下会重复占位词，且未选中时占宽；条件渲染只在已有值时显示短前缀，占位词在空状态下承担提示职责。

## Consequences

- **收益**：默认登录在关闭标签页后仍保持；跨标签页登出在一跳内完成状态清理与页面跳转；筛选工具栏在空状态与已选状态下都保持单一文案层级，label 仍可被辅助技术与 `getByLabel` 定位。
- **代价与已知上限**：`storage` 事件只在同源其他标签页触发，本标签页自身写入不会回调；前缀文本与字段语义绑定在页面模板中，新增筛选项需要同步选择短前缀；`whiteList` 是登录跳转与状态清理共用的边界，新增公开页需同时评估。

## Verification

- `frontend/src/utils/__tests__/auth-storage.test.ts` 覆盖默认读取与两分支的残留清理。
- `frontend/src/plugins/__tests__/permission-auth-sync.test.ts` 覆盖移除令牌、清空 `localStorage`、白名单只清状态、无关事件与幂等绑定。
- `frontend/src/store/modules/__tests__/user-store.test.ts` 覆盖 `clearStorage: false` 时新令牌保留、`userInfo` 清空、路由与页签重置。
- `frontend/src/utils/__tests__/filter-value.test.ts` 与 `frontend/src/utils/__tests__/style-governance.test.ts` 固定判空语义与工具栏编译样式。
- `frontend/src/views/system/user/__tests__/user-status-inline-prefix.test.ts`、`frontend/src/views/system/log/__tests__/log-inline-prefix.test.ts` 以真实组件挂载验证前缀的出现与移除。
