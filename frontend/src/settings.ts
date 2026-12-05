import {
  LayoutMode,
  ComponentSize,
  SidebarColor,
  ThemeMode,
  LanguageEnum,
  UiDensity,
} from "./enums";

const { pkg } = __APP_INFO__;

// 检查用户的操作系统是否使用深色模式
const mediaQueryList = window.matchMedia("(prefers-color-scheme: dark)");

export const defaultSettings: AppSettings = {
  // 系统Title及应用名称，默认使用 VITE_APP_TITLE 环境变量，若未配置则使用项目名称
  title: import.meta.env.VITE_APP_TITLE || pkg.name,
  // 系统版本
  version: pkg.version,
  // 是否显示设置
  showSettings: true,
  // 是否显示标签视图
  showTagsView: true,
  // 左侧布局收起时，鼠标悬停侧栏临时展开预览
  sidebarPeek: true,
  // 是否显示应用Logo
  showAppLogo: true,
  // 布局方式，默认使用左侧单列导航；双列布局仍在配置抽屉中可选
  layout: LayoutMode.LEFT,
  // 主题，根据操作系统的色彩方案自动选择
  theme: mediaQueryList.matches ? ThemeMode.DARK : ThemeMode.LIGHT,
  // 组件大小 default | medium | small | large，保留以兼容外部类型
  size: ComponentSize.DEFAULT,
  // 界面信息密度：桌面端默认紧凑档
  density: UiDensity.COMPACT,
  // 语言
  language: LanguageEnum.ZH_CN,
  // 主题颜色 - 现代办公蓝，同时驱动虹彩渐变的三个色标
  // 修改此值时需同步修改 src/styles/variables.scss
  themeColor: "#3370FF",
  // 是否显示水印
  showWatermark: false,
  // 水印内容
  watermarkContent: pkg.name,
  // 侧边栏配色方案
  sidebarColorScheme: SidebarColor.MINIMAL_WHITE,
  // 是否启用验证码 - 从环境变量读取，默认值为true
  enableCaptcha: import.meta.env.VITE_ENABLE_CAPTCHA !== "false",
};

/**
 * 认证功能配置
 */
export const authConfig = {
  /**
   * Token自动刷新开关
   *
   * true: 启用自动刷新 - ACCESS_TOKEN_INVALID时尝试刷新token
   * false: 禁用自动刷新 - ACCESS_TOKEN_INVALID时直接跳转登录页
   *
   * 适用场景：后端没有刷新接口或不需要自动刷新的项目可设为false
   */
  enableTokenRefresh: true,
} as const;

// 主题色预设 - 经典配色方案
// 注意：修改默认主题色时，需要同步修改 src/styles/variables.scss 中的 primary.base 值
export const themeColorPresets = [
  "#3370FF", // 飞书办公蓝 - 默认
  "#5E6AD2", // Linear 灰调冷靛蓝
  "#1890FF", // Ant Design 蓝 - 经典商务
  "#409EFF", // Element Plus 蓝 - 清新自然
  "#6E36D6", // Liquid Chrome 紫 - 旧版默认
  "#13C2C2", // 青色 - 科技感
  "#52C41A", // 成功绿 - 活力清新
  "#FA8C16", // 活力橙 - 温暖友好
  "#F5222D", // 警示红 - 醒目强烈
  "#2F54EB", // 深蓝 - 稳重专业
];
