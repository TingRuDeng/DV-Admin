import { defaultSettings } from "@/settings";

// 导入 Element Plus 中英文语言包
import zhCn from "element-plus/es/locale/lang/zh-cn";
import en from "element-plus/es/locale/lang/en";
import { store } from "@/store";
import { DeviceEnum } from "@/enums/settings/device-enum";
import { SidebarStatus } from "@/enums/settings/layout-enum";
import { UiDensity } from "@/enums/settings/density-enum";
import { applyUiDensity, normalizeUiDensity } from "@/utils/ui-density";
import { STORAGE_KEYS } from "@/constants";

// 首次读取 density 时兼容旧 size 键，已有 density 值则以它为准。
function resolveInitialDensity(): UiDensity {
  if (typeof localStorage === "undefined") {
    return UiDensity.COMPACT;
  }

  const storedDensity = localStorage.getItem(STORAGE_KEYS.DENSITY);
  if (storedDensity) {
    return normalizeUiDensity(storedDensity);
  }

  return normalizeUiDensity(localStorage.getItem(STORAGE_KEYS.SIZE));
}

export const useAppStore = defineStore("app", () => {
  // 设备类型
  const device = useStorage(STORAGE_KEYS.DEVICE, DeviceEnum.DESKTOP);
  // 布局大小：固定传给 Element Plus，具体尺寸由密度令牌驱动
  const size = useStorage(STORAGE_KEYS.SIZE, defaultSettings.size);
  // 界面信息密度：历史或非法持久化值在读取时统一归一化为两档
  const density = useStorage<UiDensity>(STORAGE_KEYS.DENSITY, resolveInitialDensity());
  density.value = normalizeUiDensity(density.value);
  // 语言
  const language = useStorage(STORAGE_KEYS.LANGUAGE, defaultSettings.language);
  // 侧边栏状态
  const sidebarStatus = useStorage(STORAGE_KEYS.SIDEBAR_STATUS, SidebarStatus.CLOSED);
  const sidebar = reactive({
    opened: sidebarStatus.value === SidebarStatus.OPENED,
    withoutAnimation: false,
  });

  // 顶部菜单激活路径
  const activeTopMenuPath = useStorage(STORAGE_KEYS.ACTIVE_TOP_MENU_PATH, "");

  /**
   * 根据语言标识读取对应的语言包
   */
  const locale = computed(() => {
    if (language?.value == "en") {
      return en;
    } else {
      return zhCn;
    }
  });

  // 切换侧边栏
  function toggleSidebar() {
    sidebar.opened = !sidebar.opened;
    sidebarStatus.value = sidebar.opened ? SidebarStatus.OPENED : SidebarStatus.CLOSED;
  }

  // 关闭侧边栏
  function closeSideBar() {
    sidebar.opened = false;
    sidebarStatus.value = SidebarStatus.CLOSED;
  }

  // 打开侧边栏
  function openSideBar() {
    sidebar.opened = true;
    sidebarStatus.value = SidebarStatus.OPENED;
  }

  // 切换设备
  function toggleDevice(val: string) {
    device.value = val;
  }

  /**
   * 改变布局大小
   *
   * @param val 布局大小 default | small | large
   */
  function changeSize(val: string) {
    size.value = val;
  }

  /**
   * 切换界面信息密度
   *
   * @param val 任意持久化值，归一化为 compact | comfortable
   */
  function changeDensity(val: unknown) {
    density.value = normalizeUiDensity(val);
  }

  // density 变化立即写到 <html data-density>，CSS 令牌随之切换
  watch(
    density,
    (val) => {
      if (typeof document !== "undefined") {
        applyUiDensity(val);
      }
    },
    { immediate: true }
  );
  /**
   * 切换语言
   *
   * @param val
   */
  function changeLanguage(val: string) {
    language.value = val;
  }
  // 内容最大化：只在当前会话生效，不持久化；刷新页面后恢复正常布局
  const contentMaximized = ref(false);

  function toggleContentMaximized(value = !contentMaximized.value) {
    contentMaximized.value = value;
  }

  /**
   * 混合模式顶部切换
   */
  function activeTopMenu(val: string) {
    activeTopMenuPath.value = val;
  }
  return {
    device,
    sidebar,
    language,
    locale,
    size,
    density,
    activeTopMenu,
    toggleDevice,
    changeSize,
    changeDensity,
    changeLanguage,
    toggleSidebar,
    closeSideBar,
    openSideBar,
    activeTopMenuPath,
    contentMaximized,
    toggleContentMaximized,
  };
});

/**
 * 用于在组件外部（如在Pinia Store 中）使用 Pinia 提供的 store 实例。
 * 官方文档解释了如何在组件外部使用 Pinia Store：
 * https://pinia.vuejs.org/core-concepts/outside-component-usage.html#using-a-store-outside-of-a-component
 */
export function useAppStoreHook() {
  return useAppStore(store);
}
