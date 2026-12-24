import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia, type Pinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import { LayoutMode } from "@/enums/settings/layout-enum";
import { useSettingsStore } from "@/store";
import Layouts from "../index.vue";

const routeState = vi.hoisted(() => ({
  meta: {} as Record<string, unknown>,
}));

const loadCounts = vi.hoisted(() => ({
  top: 0,
  mix: 0,
  double: 0,
  settings: 0,
}));

const mountCounts = vi.hoisted(() => ({
  settings: 0,
  settingsUnmounts: 0,
}));

vi.mock("vue-router", async (importOriginal) => {
  const actual = await importOriginal<typeof import("vue-router")>();
  return {
    ...actual,
    useRoute: () => routeState,
  };
});

vi.mock("@/layouts/modes/left/index.vue", async () => {
  const { defineComponent, h } = await import("vue");
  return {
    __esModule: true,
    default: defineComponent({
      name: "LeftLayout",
      render: () => h("div", { class: "left-layout-stub" }),
    }),
  };
});

vi.mock("@/layouts/modes/top/index.vue", async () => {
  const { defineComponent, h } = await import("vue");
  loadCounts.top += 1;
  return {
    __esModule: true,
    default: defineComponent({
      name: "TopLayout",
      render: () => h("div", { class: "top-layout-stub" }),
    }),
  };
});

vi.mock("@/layouts/modes/mix/index.vue", async () => {
  const { defineComponent, h } = await import("vue");
  loadCounts.mix += 1;
  return {
    __esModule: true,
    default: defineComponent({
      name: "MixLayout",
      render: () => h("div", { class: "mix-layout-stub" }),
    }),
  };
});

vi.mock("@/layouts/modes/double/index.vue", async () => {
  const { defineComponent, h } = await import("vue");
  loadCounts.double += 1;
  return {
    __esModule: true,
    default: defineComponent({
      name: "DoubleLayout",
      render: () => h("div", { class: "double-layout-stub" }),
    }),
  };
});

vi.mock("@/layouts/components/Settings/index.vue", async () => {
  const { defineComponent, h, onBeforeUnmount } = await import("vue");
  loadCounts.settings += 1;
  return {
    __esModule: true,
    default: defineComponent({
      name: "MockSettingsPanel",
      setup() {
        mountCounts.settings += 1;
        onBeforeUnmount(() => {
          mountCounts.settingsUnmounts += 1;
        });
        return () => h("div", { class: "settings-stub" });
      },
    }),
  };
});

describe("layouts lazy loading", () => {
  let pinia: Pinia;

  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute("style");
    pinia = createPinia();
    setActivePinia(pinia);
    routeState.meta = {};
    mountCounts.settings = 0;
    mountCounts.settingsUnmounts = 0;
  });

  function mountLayouts() {
    return mount(Layouts, {
      global: {
        plugins: [pinia],
      },
    });
  }

  it("does not mount Settings until settingsVisible becomes true and keeps it after closing", async () => {
    const wrapper = mountLayouts();
    const settingsStore = useSettingsStore(pinia);
    await flushPromises();

    expect(wrapper.find(".left-layout-stub").exists()).toBe(true);
    expect(wrapper.find(".settings-stub").exists()).toBe(false);
    expect(loadCounts.settings).toBe(0);
    expect(mountCounts.settings).toBe(0);

    settingsStore.settingsVisible = true;
    await vi.waitFor(() => {
      expect(wrapper.find(".settings-stub").exists()).toBe(true);
    });

    expect(loadCounts.settings).toBe(1);
    expect(mountCounts.settings).toBe(1);
    const mountedSettings = wrapper.find(".settings-stub").element;

    settingsStore.settingsVisible = false;
    await flushPromises();
    await nextTick();

    expect(wrapper.find(".settings-stub").exists()).toBe(true);
    expect(mountCounts.settingsUnmounts).toBe(0);
    expect(wrapper.find(".settings-stub").element).toBe(mountedSettings);

    settingsStore.settingsVisible = true;
    await flushPromises();
    await nextTick();

    expect(loadCounts.settings).toBe(1);
    expect(mountCounts.settings).toBe(1);
    expect(wrapper.find(".settings-stub").element).toBe(mountedSettings);
    wrapper.unmount();
  });

  it("resolves and switches layout components across layout modes", async () => {
    const wrapper = mountLayouts();
    const settingsStore = useSettingsStore(pinia);
    await flushPromises();

    expect(wrapper.find(".left-layout-stub").exists()).toBe(true);

    const cases: Array<[LayoutMode, string]> = [
      [LayoutMode.TOP, ".top-layout-stub"],
      [LayoutMode.MIX, ".mix-layout-stub"],
      [LayoutMode.DOUBLE, ".double-layout-stub"],
      [LayoutMode.LEFT, ".left-layout-stub"],
    ];

    for (const [mode, selector] of cases) {
      settingsStore.updateLayout(mode);
      await vi.waitFor(() => {
        expect(wrapper.find(selector).exists()).toBe(true);
      });

      for (const [otherMode, otherSelector] of cases) {
        if (otherMode !== mode) {
          expect(wrapper.find(otherSelector).exists()).toBe(false);
        }
      }
    }
    wrapper.unmount();
  });
});
