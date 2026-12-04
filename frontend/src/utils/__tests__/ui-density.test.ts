import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import { STORAGE_KEYS } from "@/constants";
import { UiDensity } from "@/enums/settings/density-enum";
import { useAppStore } from "@/store/modules/app-store";
import { applyUiDensity, normalizeUiDensity } from "@/utils/ui-density";

describe("ui density", () => {
  beforeEach(() => {
    localStorage.clear();
    delete document.documentElement.dataset.density;
    setActivePinia(createPinia());
  });

  it("normalizes supported and legacy density values", () => {
    expect(normalizeUiDensity(UiDensity.COMFORTABLE)).toBe(UiDensity.COMFORTABLE);
    expect(normalizeUiDensity("large")).toBe(UiDensity.COMFORTABLE);
    expect(normalizeUiDensity(UiDensity.COMPACT)).toBe(UiDensity.COMPACT);
    expect(normalizeUiDensity("small")).toBe(UiDensity.COMPACT);
    expect(normalizeUiDensity(undefined)).toBe(UiDensity.COMPACT);
  });

  it("writes the normalized density to the given root", () => {
    const root = document.createElement("div");

    expect(applyUiDensity("large", root)).toBe(UiDensity.COMFORTABLE);
    expect(root.dataset.density).toBe(UiDensity.COMFORTABLE);

    expect(applyUiDensity("unknown", root)).toBe(UiDensity.COMPACT);
    expect(root.dataset.density).toBe(UiDensity.COMPACT);
  });

  it("keeps app store density and document root in sync", async () => {
    const store = useAppStore();

    expect(store.density).toBe(UiDensity.COMPACT);
    expect(document.documentElement.dataset.density).toBe(UiDensity.COMPACT);

    store.changeDensity(UiDensity.COMFORTABLE);
    await nextTick();

    expect(document.documentElement.dataset.density).toBe(UiDensity.COMFORTABLE);
    expect(localStorage.getItem(STORAGE_KEYS.DENSITY)).toBe(UiDensity.COMFORTABLE);
  });

  it("migrates the legacy size=large value into comfortable density", async () => {
    localStorage.setItem(STORAGE_KEYS.SIZE, "large");

    const store = useAppStore();
    await nextTick();

    expect(store.density).toBe(UiDensity.COMFORTABLE);
    expect(document.documentElement.dataset.density).toBe(UiDensity.COMFORTABLE);
    expect(localStorage.getItem(STORAGE_KEYS.DENSITY)).toBe(UiDensity.COMFORTABLE);
  });

  it("prefers an explicit density over the legacy size key", async () => {
    localStorage.setItem(STORAGE_KEYS.SIZE, "large");
    localStorage.setItem(STORAGE_KEYS.DENSITY, UiDensity.COMPACT);

    const store = useAppStore();
    await nextTick();

    expect(store.density).toBe(UiDensity.COMPACT);
    expect(document.documentElement.dataset.density).toBe(UiDensity.COMPACT);
  });
});
