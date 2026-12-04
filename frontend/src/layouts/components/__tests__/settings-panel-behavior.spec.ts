import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia, type Pinia } from "pinia";
import { createI18n } from "vue-i18n";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ThemeMode } from "@/enums";
import { useSettingsStore } from "@/store";
import InterfaceSection from "../Settings/InterfaceSection.vue";
import ThemeSection from "../Settings/ThemeSection.vue";

const messages = {
  "zh-CN": {
    settings: {
      theme: "主题设置",
      interface: "界面设置",
      themeColor: "主题颜色",
      showTagsView: "显示页签",
      sidebarPeek: "收起时悬停展开",
      showAppLogo: "显示Logo",
      showWatermark: "显示水印",
      sidebarColorScheme: "侧边栏配色",
      classicBlue: "经典蓝",
      minimalWhite: "极简白",
    },
    login: {
      light: "明亮",
      dark: "暗黑",
    },
  },
};

function mountSection(component: typeof ThemeSection | typeof InterfaceSection, pinia: Pinia) {
  const i18n = createI18n({
    legacy: false,
    locale: "zh-CN",
    messages,
  });
  vi.stubGlobal("useI18n", () => ({ t: (key: string) => i18n.global.t(key) }));

  return mount(component, {
    global: {
      plugins: [pinia, i18n],
    },
  });
}

describe("settings panel behavior", () => {
  let pinia: Pinia;

  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute("style");
    pinia = createPinia();
    setActivePinia(pinia);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("renders all ten preset swatches and switches the theme color", async () => {
    const wrapper = mountSection(InterfaceSection, pinia);
    const store = useSettingsStore(pinia);
    const swatches = wrapper.findAll(".color-swatch");

    expect(swatches).toHaveLength(10);
    expect(swatches[0].attributes("title")).toBe("#3370FF");
    expect(swatches[1].attributes("title")).toBe("#5E6AD2");

    await swatches[1].trigger("click");

    expect(store.themeColor).toBe("#5E6AD2");
    expect(swatches[1].attributes("aria-pressed")).toBe("true");
    expect(swatches[0].attributes("aria-pressed")).toBe("false");
  });

  it("switches between light and dark themes from the segmented control", async () => {
    const wrapper = mountSection(ThemeSection, pinia);
    const store = useSettingsStore(pinia);
    const [lightButton, darkButton] = wrapper.findAll(".theme-segmented__item");

    await darkButton.trigger("click");

    expect(store.theme).toBe(ThemeMode.DARK);
    expect(darkButton.attributes("aria-checked")).toBe("true");
    expect(lightButton.attributes("aria-checked")).toBe("false");

    await lightButton.trigger("click");

    expect(store.theme).toBe(ThemeMode.LIGHT);
    expect(lightButton.attributes("aria-checked")).toBe("true");
  });
});
