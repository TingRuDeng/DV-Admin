# Frontend Style Layers

The frontend style system is organized in this order:

`tokens -> theme -> foundation -> skins -> pages`

The compiled entry (`styles/index.scss`) inserts the compatibility layers ahead of the shared layers:
`tokens -> theme -> design-system -> element-plus -> element-plus-custom -> foundation -> skins -> pages -> responsive -> minimal-saas`.
This keeps the skin and page layers authoritative over the legacy Element Plus compatibility files.

## Layer responsibilities

- `tokens`: shared design values such as color, spacing, radius, shadow, motion, and z-index
- `theme`: light/dark mode and Element Plus variable bridges
- `foundation`: reset, base document styles, and page-shell layout rules
- `skins`: reusable panel, form, table, dialog, drawer, tag, button, toolbar, menu, tree, and chrome appearances
- `pages`: page-only exceptions for route views that have already been migrated

## Modern precision tool visual system

The visual decision record is [ADR-0002](../../../docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md). The system keeps the Liquid Chrome glass material but converges it into a quieter internal-tool look: `#F4F5F8` light canvas, `#0B0D12` dark canvas, `#3370FF` default preset, solid-color micro controls, and no metal-ball avatars or oversized display clock.

- Iridescent stops `--ff-iri-a/b/c` and `--ff-on-iri` are written at runtime by `generateIridescentStops` / `applyIridescence` in `src/utils/theme.ts`, derived from the current preset color with a same-hue `[-6°, 0°, +6°]` transition. The values in `tokens/_color.scss` are only the default-preset fallback (`#3370FF`).
- Radii are centralized in `tokens/_radius.scss`: panel `12px`, overlay/dialog/sheet `16px`, control/input/button/menu `8px`, chip `999px`, shell `10px`. Do not introduce one-off button or card radii.
- Glass surfaces use the `ff-glass` mixin from `foundation/_glass.scss`. The blur lives on `::before` and the host gets `isolation: isolate`, so the host never becomes the containing block of `position: fixed` descendants.
- Shell chrome is flush and solid: navbar `48px`, tags bar `34px`, `--ff-shell-gap: 0px`. Panels use opaque `--ff-color-bg-panel` cards; the blur is reserved for poppers and the mobile/peek sidebar overlays only.
- Management pages fuse the filter card and data card into one panel: the toolbar panel keeps a top radius and a bottom divider, the data panel removes its top border and top radius, and the data header is a compact right-aligned tool row.
- `backdrop-filter` may appear only in `foundation/_glass.scss` and `skins/_popper.scss`. Custom cursors (`cursor: url(`) and WebGL canvases are not allowed.
- Files that call the mixin must `@use "../foundation/glass" as *;` explicitly; style tests compile without the Vite `additionalData` injection.
- Page styles that must reach Element Plus internals are global files under `pages/`, rooted at the page class (for example `.ff-login-page`), and must not use `:deep(`. The login page is a centered `400px` brand card; the dashboard is a compact identity bar, four metric cards, and a `7fr / 5fr` workbench.
- The navbar menu search pill lives in `skins/_chrome.scss`. `.menu-search` keeps a fixed 168px slot in the flow and `.menu-search__field` is absolutely positioned, so it grows leftward to 260px on focus without reflowing the header. Its teleported `.menu-search__panel` joins the popper glass list in `skins/_popper.scss` and the dark popper fallback in `theme/_dark.scss`; other custom teleported popups should do the same instead of writing their own `backdrop-filter`.

## Page composition rule

New admin pages should compose:

- `PageShell`
- `FilterPanel`
- `DataPanel`

Use UnoCSS mainly for layout and small local utilities. Keep shared visual styling inside `skins/*`.

## Management page composition

System management pages use one standard composition:

`PageShell.ff-management-page` + `ManagementToolbar` + `.ff-management-data > ProTable`

- `ManagementToolbar` wraps `ProSearch` and owns the shared action row: search and reset hug the last filter item, while the divider plus page-level `#actions` and the overflow `#overflow-actions` dropdown (gated by `overflowPerms`) form one right-aligned group. Pages without page-level actions keep search/reset immediately after the filters.
- The page wraps `ProTable` in `.ff-management-data` so the table panel fills the remaining vertical space; page-level `#actions` inside `ProTable` only keeps column or density tools.
- `skins/_management.scss` carries the toolbar, card-fusion, `.ff-management-sort`, `.ff-management-code`, `.ff-management-code-link`, `.ff-management-status`, and `.ff-management-row-actions` semantics. These classes follow the light/dark solid panel material and symmetric radii; they do not introduce grid backgrounds, pointer tracking, or asymmetric cut corners.

## Information density

`UiDensity` has two semantic levels: `compact` (desktop default) and `comfortable`.

- `enums/settings/density-enum.ts` defines the enum, and `utils/ui-density.ts` normalizes values and writes `document.documentElement.dataset.density`.
- The first-paint inline script in `index.html` reads `vea:ui:density` and falls back to the legacy `vea:app:size="large"` mapping, so the shell never flashes a different density before the app mounts.
- `app-store` persists the value, and the navbar `SizeSelect` switches between the two levels.
- `tokens/_typography.scss` maps both levels to `--ff-font-size-*`, `--ff-control-height`, `--ff-menu-*`, `--ff-table-row-height`, and Element Plus `--el-component-size` / `--el-font-size-base`. The `max-width: 767px` fallback keeps touch targets at 38px.
- `ProTable` calls `appStore.changeDensity(...)`; its density button only flips the global level and no longer sets an Element Plus table `size`.

## Compatibility rule

`_minimal-saas.scss` is now a compatibility layer for non-migrated pages. Do not add new `glass-panel` or `minimal-*` usages in new code.

Treat `_minimal-saas.scss` as a frozen legacy shim. The only allowed responsibilities are:

- text-fill fallback for dark layout containers
- brand gradient preservation for logo/title text
- utility-class dark fallbacks under `.app-container`

Legacy `minimal-*` and `glass-panel` aliases are no longer part of the active stylesheet graph.

## Override rule

Keep `:deep()` and `!important` inside shared skin overrides unless a page-specific exception is unavoidable.

## 壳层交互约定

- 壳层贴边：顶栏 `48px`、页签栏 `34px`，侧栏与顶栏不再留悬浮间隙或外圆角；仅悬停预览和移动端抽屉保留玻璃投影。
- `foundation/_view-transition.scss` 只负责主题切换时 `::view-transition-old/new(root)` 的层级和关闭默认淡化，圆形扩散动画由 `ThemeToggle.vue` 在脚本里驱动。
- 内容最大化统一用布局根节点上的 `.is-content-maximized`，样式集中在 `skins/_chrome.scss`，布局文件不各自处理；页签栏保留为恢复入口，内容高度按 `34px` 页签计算。
- 左侧布局的悬停预览用 `.layout__sidebar--peeking`，投影画在玻璃层 `::before` 上，宿主不加 `filter` 或 `transform`。
