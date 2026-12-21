# Frontend Style Layers

The frontend style system is organized in this order:

`tokens -> theme -> foundation -> skins -> pages`

The compiled entry (`styles/index.scss`) resolves the full order:
`tokens -> theme -> element-plus -> foundation -> skins -> pages -> responsive`.
Element Plus base rules live in `element-plus.scss` and the top of the matching `skins/*` modules, so the skin and page layers remain authoritative.

## Layer responsibilities

- `tokens`: shared design values such as color, spacing, radius, shadow, motion, and z-index
- `theme`: light/dark mode and Element Plus variable bridges
- `element-plus`: base Element Plus component and pagination overrides that must load before the shared layers
- `foundation`: reset, base document styles, and page-shell layout rules
- `skins`: reusable panel, form, table, dialog, drawer, tag, button, toolbar, menu, tree, and chrome appearances
- `pages`: page-only exceptions for route views that have already been migrated

## Modern precision tool visual system

The visual decision record is [ADR-0002](../../../docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md). The system keeps the Liquid Chrome glass material but converges it into a quieter internal-tool look: `#F4F5F8` light canvas, `#0B0D12` dark canvas, `#3370FF` default preset, solid-color micro controls, and no metal-ball avatars or oversized display clock.

- Iridescent stops `--ff-iri-a/b/c` and `--ff-on-iri` are written at runtime by `generateIridescentStops` / `applyIridescence` in `src/utils/theme.ts`, derived from the current preset color with a same-hue `[-6°, 0°, +6°]` transition. The values in `tokens/_color.scss` are only the default-preset fallback (`#3370FF`).
- Radii are centralized in `tokens/_radius.scss`: panel `12px`, overlay/dialog/sheet `16px`, control/input/button/menu `8px`, chip `999px`, shell `10px`. Do not introduce one-off button or card radii.
- Glass surfaces use the `ff-glass` mixin from `foundation/_glass.scss`. The blur lives on `::before` and the host gets `isolation: isolate`, so the host never becomes the containing block of `position: fixed` descendants.
- Shell chrome is flush and solid: navbar `48px`, tags bar `34px`, `--ff-shell-gap: 0px`. Panels use opaque `--ff-color-bg-panel` cards; the blur is reserved for poppers and the mobile/peek sidebar overlays only.
- Management pages fuse the filter card and data card into one panel: the toolbar panel keeps a top radius and a bottom divider, the data panel removes its top border and top radius, and the data header is a compact right-aligned tool row that collapses entirely when a page passes no header actions.
- `backdrop-filter` may appear only in `foundation/_glass.scss` and `skins/_popper.scss`. Custom cursors (`cursor: url(`) and WebGL canvases are not allowed.
- Files that call the mixin must `@use "../foundation/glass" as *;` explicitly; style tests compile without the Vite `additionalData` injection.
- Page styles that must reach Element Plus internals are global files under `pages/`, rooted at the page class (for example `.ff-login-page`), and must not use `:deep(`. The login homepage (including login, registration, and password reset switching) and the OIDC callback share the centered `400px` single-column glass card (`.ff-login-page__slab`) with no promotional copy. The dashboard is a compact identity bar, four metric cards, and a `7fr / 5fr` workbench.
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
- The page wraps `ProTable` in `.ff-management-data` so the data area shrinks to its content height and the pagination bar sits directly below the data rows; `.ff-management-page` overrides `PageShell`'s `min-height: 100%` with `min-height: 0`. Page-level `#actions` inside `ProTable` only keeps column tools, and pages that pass none get no header row at all.
- `skins/_management.scss` carries the toolbar, card-fusion, `.ff-management-sort`, `.ff-management-code`, `.ff-management-code-link`, `.ff-management-status`, and `.ff-management-row-actions` semantics. These classes follow the light/dark solid panel material and symmetric radii; they do not introduce grid backgrounds, pointer tracking, or asymmetric cut corners.
- `.ff-status-tag` renders a 7px semantic dot plus regular text with no background or border; `info` uses a hollow ring. `.ff-management-status` only aligns that tag in table cells and must not add a second dot.
- Row actions default to neutral text buttons. `.ff-row-action-icon` is a 26px icon square whose label is visually hidden for screen readers; success/warning actions keep an outlined primary treatment, danger actions keep the danger color, and other actions hide the icon so labels stay text-aligned.

## Compatibility rule

The legacy `_minimal-saas.scss` shim has been fully retired. The entry no longer imports it, and the old `minimal-*` / `glass-panel` aliases are not part of the active stylesheet graph.

The only surviving dark-mode fallback is the WebKit text-fill reset for layout containers (`.layout-wrapper`, `.layout`, `.ff-page-shell`, `.app-container` and their descendants), which now lives in `theme/_dark.scss`. Templates must use `--ff-color-text-*` semantic tokens instead of light-only utility classes such as `text-slate-*`, `bg-slate-50`, `border-slate-100`, `bg-white`, or `bg-[#f8fafc]`; `theme-dark-utilities.test.ts` guards against reintroduction.

## Override rule

Keep `:deep()` and `!important` inside shared skin overrides unless a page-specific exception is unavoidable.

## 壳层交互约定

- 壳层贴边：顶栏 `48px`、页签栏 `34px`，侧栏与顶栏不再留悬浮间隙或外圆角；仅悬停预览和移动端抽屉保留玻璃投影。
- `foundation/_view-transition.scss` 只负责主题切换时 `::view-transition-old/new(root)` 的层级和关闭默认淡化，圆形扩散动画由 `ThemeToggle.vue` 在脚本里驱动。
- 内容最大化统一用布局根节点上的 `.is-content-maximized`，样式集中在 `skins/_chrome.scss`，布局文件不各自处理；页签栏保留为恢复入口，内容高度按 `34px` 页签计算。
- 左侧布局的悬停预览用 `.layout__sidebar--peeking`，投影画在玻璃层 `::before` 上，宿主不加 `filter` 或 `transform`。
