import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import { STORAGE_KEYS } from "@/constants";
import { LayoutMode } from "@/enums/settings/layout-enum";
import { defaultSettings } from "@/settings";
import { useSettingsStore } from "@/store/modules/settings-store";

const LEGACY_DEFAULT_THEME_COLORS = ["#FF705C", "#6E36D6"] as const;

describe("useSettingsStore 主题色迁移", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    document.documentElement.removeAttribute("style");
  });

  it("默认使用左侧单列导航，同时保留其他布局可选", () => {
    const store = useSettingsStore();

    expect(defaultSettings.layout).toBe(LayoutMode.LEFT);
    expect(store.layout).toBe(LayoutMode.LEFT);
    expect(defaultSettings.showTagsView).toBe(true);
    expect(defaultSettings.sidebarPeek).toBe(true);
  });

  it("新用户直接使用现代办公蓝默认色", () => {
    const store = useSettingsStore();

    expect(store.themeColor).toBe(defaultSettings.themeColor);
    expect(defaultSettings.themeColor).toBe("#3370FF");
  });

  it.each(LEGACY_DEFAULT_THEME_COLORS)(
    "本地存储里的历史默认色 %s 一次性迁移为新默认色，不区分大小写",
    async (legacyColor) => {
      localStorage.setItem(STORAGE_KEYS.THEME_COLOR, legacyColor.toLowerCase());

      const store = useSettingsStore();
      // useStorage 在下一个 tick 才把新值写回本地存储
      await nextTick();

      expect(store.themeColor).toBe(defaultSettings.themeColor);
      expect(localStorage.getItem(STORAGE_KEYS.THEME_COLOR)).toBe(defaultSettings.themeColor);
      expect(localStorage.getItem(STORAGE_KEYS.THEME_COLOR_MIGRATION)).toBe("precision-tool");
    }
  );

  it("用户自选的其他颜色保持不动", () => {
    localStorage.setItem(STORAGE_KEYS.THEME_COLOR, "#13C2C2");

    const store = useSettingsStore();

    expect(store.themeColor).toBe("#13C2C2");
  });

  it("迁移只做一次，之后主动选回历史默认色会被保留", async () => {
    localStorage.setItem(STORAGE_KEYS.THEME_COLOR, "#FF705C");
    const store = useSettingsStore();
    expect(store.themeColor).toBe(defaultSettings.themeColor);

    store.updateThemeColor("#FF705C");
    await nextTick();

    setActivePinia(createPinia());
    const reloaded = useSettingsStore();

    expect(reloaded.themeColor).toBe("#FF705C");
  });

  it("主题色变化时同步写入虹彩色标", async () => {
    const store = useSettingsStore();
    const before = document.documentElement.style.getPropertyValue("--ff-iri-b");

    store.updateThemeColor("#13C2C2");
    await nextTick();

    const after = document.documentElement.style.getPropertyValue("--ff-iri-b");
    expect(before).toMatch(/^#[0-9a-f]{6}$/i);
    expect(after).toMatch(/^#[0-9a-f]{6}$/i);
    expect(after).not.toBe(before);
  });
});
