---
ai_summary:
  purpose: "记录 DV-Admin 前端现代精密工具风视觉系统的已接受决策、否决效果、token 分层与玻璃写法约束。"
  read_when:
    - "修改前端配色、字体、玻璃面板、动效或主题预设色时"
    - "准备给页面加新的视觉效果或新的 backdrop-filter 时"
  source_of_truth:
    - "docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md"
    - "frontend/src/styles/README.md"
    - "frontend/src/styles/tokens/_color.scss"
    - "frontend/src/styles/tokens/_glass.scss"
    - "frontend/src/styles/foundation/_glass.scss"
    - "frontend/src/utils/theme.ts"
    - "frontend/src/store/modules/settings-store.ts"
    - "frontend/src/settings.ts"
    - "frontend/src/utils/__tests__/style-governance.test.ts"
  verify_with:
    - "python3 scripts/validate_docs.py . --profile generic"
    - "pnpm --dir frontend exec vitest run src/utils/__tests__"
    - "pnpm --dir frontend run quality"
  stale_when:
    - "tokens、玻璃 mixin、虹彩推导或默认预设色变化"
    - "backdrop-filter 允许清单或自定义光标、WebGL 禁令变化"
    - "登录页、首页工作台或壳层视觉结构重做"
---

# ADR-0002：前端采用现代精密工具风视觉系统（Liquid Chrome 收敛版）

- **状态：** Accepted
- **决策日期：** 2026-09-24
- **前置决策：** [ADR-0001](./ADR-0001-FRONTEND-MODERNIZATION.md)（本 ADR 只换视觉，不突破其兼容边界）

## Purpose

确定 DV-Admin 前端的视觉语言、被否决的效果、token 分层和玻璃材质写法，让后续视觉改动有统一的取舍依据，不再回到"深色画布 + 霓虹珊瑚"或引入高成本特效。

## Source of truth

- `docs/ADR-0002-LIQUID-CHROME-VISUAL-SYSTEM.md`
- `frontend/src/styles/README.md`
- `frontend/src/styles/tokens/_color.scss`、`frontend/src/styles/tokens/_glass.scss`
- `frontend/src/styles/foundation/_glass.scss`
- `frontend/src/utils/theme.ts`（`generateIridescentStops`、`applyIridescence`）
- `frontend/src/store/modules/settings-store.ts`、`frontend/src/settings.ts`
- `frontend/src/utils/__tests__/style-governance.test.ts`

## Key facts

- 视觉语言：浅色画布 `#F4F5F8`、深色画布 `#0B0D12`，面板是半透明白玻璃加细描边，展示字体为自托管 Geist。主按钮使用纯色强调底，hover / focus 切到更深的 `--ff-iri-c`，不再铺虹彩渐变或平移背景；导航、页签、开关、复选、单选和徽标改为单色微控件；不再使用金属球控件、巨字海报和大号时钟。深色和浅色两种模式都保留。
- 状态标签改为 7px 彩点加常规文字，无底色、无描边（`info` 为空心圆环），语义色只落在圆点上；表格行操作默认中性灰文字按钮，图标方格与主业务动作才是视觉重点。
- 预设色驱动色彩：设置面板和 store 字段不变，共 10 个预设，默认 `#3370FF`（飞书办公蓝），第二预设 `#5E6AD2`（Linear 灰调冷靛蓝）；`--ff-iri-a/b/c` 与 `--ff-on-iri` 由 `generateIridescentStops` 按预设色的 OKLCH 色相在运行时推导。
- 同色系微过渡：三段色标只做 `[-6°, 0°, +6°]` 的色相偏移。深色模式明度 `0.78 / 0.75 / 0.72`、彩度 `0.11 / 0.13 / 0.12`，配 `#0b0b10` 文字；浅色模式明度 `0.54 / 0.5 / 0.46`、彩度 `0.19 / 0.21 / 0.2`，配白色文字。
- 旧默认色 `#FF705C` 与 `#6E36D6` 只在 `vea:ui:theme_color_migration` 不等于 `precision-tool` 时迁移一次到 `#3370FF`；之后用户主动选回历史色不受影响。
- 圆角收敛为面板 `12px`、弹层/对话框 `16px`、按钮/输入/菜单项/页签 `8px`（仅圆标保留 `999px` 胶囊形；状态标签改为无底彩点文字，不再使用胶囊底）；按钮不再混搭胶囊与方角。
- 登录主页是 `840px` 双栏企业门户：左侧深蓝精密背景承载 DV-Admin 品牌、标题、通用描述与 RBAC 能力亮点，右侧登录面板承载登录表单；`767px` 以下退化为单栏并隐藏亮点列表。注册与 OIDC 回调继续复用默认 `400px` 单栏玻璃卡片。首页是紧凑身份顶栏、四格指标与 `7fr / 5fr` 双栏工作台。
- 玻璃模糊只允许出现在 `foundation/_glass.scss` 的 `ff-glass` mixin 和 `skins/_popper.scss`，由 style-governance 测试强制。
- 全站使用系统光标，`src` 下不允许 `cursor: url(` 和 WebGL canvas，同样由 style-governance 测试强制。
- 交互只有 hover 变色和进场动画，且收敛到 `180–320ms`。`prefers-reduced-motion` 下关闭进场、路由过渡和数值动画。

## How to verify

- quick: `python3 scripts/validate_docs.py . --profile generic`
- quick: `pnpm --dir frontend exec vitest run src/utils/__tests__`
- full: `pnpm --dir frontend run quality`
- full: `pnpm --dir frontend run test:e2e:smoke`

## Stale when

- tokens、玻璃 mixin、虹彩推导参数或默认预设色变化。
- style-governance 的 backdrop-filter 允许清单、光标或 WebGL 禁令调整。
- 登录页、首页工作台或壳层的视觉结构被重新设计。
- 新 ADR 取代本视觉系统。

---

## 背景

原视觉是"深色画布 + 霓虹珊瑚"，产品方希望对标 Awwwards / FWA / CSS Design Awards 的视觉品质，并且不接受描述性的装饰文字。三个 HTML 原型（Acid Ink、Editorial Klein、Liquid Chrome）并排对比后，选定 Liquid Chrome。

改造受 ADR-0001 的兼容边界约束：不改后端菜单字段、组件路径、共享 API、store 协议，也不改 ProSearch / ProTable / ProFormDrawer 协议；页面模板只在登录页和首页工作台调整，其他页面通过全局 skin 换装。

## 决策

### 1. 保留与否决的效果

| 效果 | 结论 | 原因 |
|------|------|------|
| 玻璃面板、同色系主色、极细展示字、单色微控件 | 采用 | 原型的核心识别度，成本可控 |
| 静态虹彩光池（`body::before` 上的 radial-gradient） | 采用 | 给玻璃提供可折射的底色，不动画、不用 JS |
| 进场动画、路由淡入、hover 变色 | 采用 | 纯 CSS，可被 reduced-motion 关闭 |
| WebGL / canvas 液态金属背景、银色金属团 | 否决 | 持续占用 GPU，与管理后台的长时间使用场景不符 |
| 自定义光标、指针液滴、点击飞溅 | 否决 | 影响可用性与可访问性，全站保持系统光标 |
| 磁吸按钮、卡片倾斜、跟随指针高光、字母抬起 | 否决 | 管理后台以效率为先，这类效果会干扰点击目标 |
| 果冻形变的弹窗和抽屉 | 否决 | 弹层只做滑入加淡入 |
| 主题切换的圆形扩散（View Transitions） | 采用（例外） | 从点击位置扩散新主题，坐标只在点击时取一次、不跟随指针；不支持 View Transitions 或开启减少动效时直接切换 |
| 收起侧栏的悬停预览、页签拖拽排序 | 采用 | 都是用户主动触发的交互；悬停预览只是组件内的临时状态，不改写持久化的侧栏展开状态 |

### 2. token 分层

沿用 `tokens -> theme -> foundation -> skins -> pages`，并沿用 `--ff-*` 命名：

- `tokens/_color.scss`：画布、正文四级（primary / regular / secondary / dim）、线条、hover / press、`--ff-iri*` 兜底值和浅色面板/弹层表面色。旧的 8 个 `--ff-accent*`、`--ff-shell-*` 颜色别名已清零，全仓统一引用正式 token；壳层仅保留 `--ff-shell-surface-muted`、`--ff-shell-active`、`--ff-shell-overlay` 与布局尺寸 token。
- `tokens/_glass.scss`：`--ff-glass`、`--ff-glass-strong`、`--ff-glass-tint`、`--ff-glass-edge`、`--ff-glass-hi`、`--ff-glass-fx(-thick)`、`--ff-glass-fallback` 和光池色 `--ff-glow-*`，深浅两组值。
- `tokens/_typography.scss`：Geist 与 Geist Mono 的 Latin 子集 woff2 放在 `src/assets/fonts/` 并附 OFL 许可；中文回落到系统字体。
- `tokens/_motion.scss`：`--ff-ease-out`、`--ff-ease-standard`、`--ff-ease-spring` 和三档时长。
- `theme/_element-plus.scss`：`:root` 与 `html.dark` 各写一份 Element Plus 变量桥接，覆盖 EP 自带的 dark css-vars。
- `variables.scss` 只放 Sass 变量（它会被注入到所有 SCSS），不写会产生 CSS 输出的规则。

### 3. 预设色推导规则

`generateIridescentStops(primary, theme)` 以预设色的 OKLCH 色相 h 为中心取三个色标：

- 深色模式：色相偏移 −6° / 0° / +6°，明度 `0.78 / 0.75 / 0.72`、彩度 `0.11 / 0.13 / 0.12`，`--ff-on-iri` 为 `#0b0b10`。
- 浅色模式：色相偏移 −6° / 0° / +6°，明度 `0.54 / 0.5 / 0.46`、彩度 `0.19 / 0.21 / 0.2`，`--ff-on-iri` 为白色。
- 三段色标只做同色系微过渡，不再跨 140° 生成彩虹；超出 sRGB 色域时保持明度和色相、二分降彩度；与 on-iri 文字对比度低于 4.5:1 时按 0.01 步长调整明度直到达标。
- 默认预设 `#3370FF` 的静态兜底为：浅色 `#0b69da` / `#1e54d8` / `#3044c5`，深色 `#8ab9fd` / `#84acff` / `#87a0f0`；全部 10 个预设色在深浅模式下都保持 `>= 4.5:1` 对比度。
- settings-store 在已有的 `watch([theme, themeColor])` 里紧跟 `applyTheme` 调用 `applyIridescence`，store 字段和 action 不变。
- "经典蓝"侧栏在 `html.sidebar-color-blue` 下改为蓝调玻璃加白字，仍只在浅色模式出现。

### 4. 玻璃写法约束

- 统一用 `@include ff-glass($variant, $position, $inset)`。模糊画在 `::before` 上，宿主设 `isolation: isolate`。原因是 `backdrop-filter`、`filter`、`transform` 放在宿主上会让它成为 `position: fixed` 后代的包含块（mix 布局移动端侧栏会被带偏）。
- 壳层宿主（侧栏、顶栏、面板）不加 `filter` 或 `transform`；进场动画用 `backwards` 填充，结束后不残留 transform。动画进行中玻璃模糊暂时缺席是可接受的代价。
- 表格固定列、粘性表头和 `.el-menu--popup` 保留元素自身的近不透明底色，防止滚动内容透出。
- 使用 mixin 的文件必须显式 `@use "../foundation/glass" as *;`，因为样式测试用的 `sass.compile` 不带 additionalData。
- 不新增 `.glass-panel` 类名。
- 渐变文字用 `color: transparent` 加 `background-clip: text`，不用 `-webkit-text-fill-color`：历史兼容垫片 `_minimal-saas.scss` 已全部退场，其唯一保留的深色兜底现位于 `theme/_dark.scss`，仍会把 `.ff-page-shell` 内的 text-fill 强制回填为 `currentColor`。

### 5. 性能边界

- 同屏常驻的 backdrop-filter 只有侧栏、顶栏、页面面板和登录卡片这几层，外加按需出现的弹层；首页快捷入口和指标卡只用半透明底与细描边，不逐个模糊。
- 光池是静态渐变，不动画、不跟随指针；页面不引入 canvas、WebGL 或新的运行时动画依赖，`animate.css` 已移除。
- 构建总 JS 与构建时间的三次中位数不得比改造前回退超过 10%，沿用 ADR-0001 的硬停止条件。

## 正面后果

- 视觉由少量 token 和一个 mixin 驱动，换预设色时整套虹彩自动协调且保证对比度。
- 高风险写法（宿主 backdrop-filter、自定义光标、WebGL）被测试拦截，不会随页面改动回流。
- 业务页面零模板改动即可换装，ADR-0001 的协议边界保持不变。

## 负面后果与成本

- 玻璃依赖 `backdrop-filter`，不支持的浏览器回落为不透明 tint，观感较平。
- 进场动画进行中玻璃模糊暂时缺席。
- 旧的 8 个 `--ff-accent*`、`--ff-shell-*` 颜色别名已清零，剩余 `variables.scss` 的 Element Plus 主色/圆角桥接记录在 [TECH_DEBT.md](./TECH_DEBT.md)。
- 注册与重置密码表单在当前路由下不可达，保持原样未重做。

## 兼容边界

以下变化不属于本 ADR 授权的范围，需要新的决策：

- 修改后端菜单字段、组件路径、共享 API、store 字段或 Pro 组件协议。
- 在 mixin 和 popper skin 以外新增 `backdrop-filter`，或引入 canvas / WebGL / 自定义光标。
- 为视觉效果逐页批量改写业务页模板。
