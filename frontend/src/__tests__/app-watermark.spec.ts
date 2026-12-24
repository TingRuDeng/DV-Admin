import { mount } from "@vue/test-utils";
import { defineComponent, h, nextTick, onMounted, onUnmounted, reactive } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";

const storeStateHolder = vi.hoisted(() => ({
  state: { showWatermark: false, theme: "light" } as {
    showWatermark: boolean;
    theme: string;
  },
}));

vi.mock("@/store", () => ({
  useAppStore: () => ({ locale: "zh-cn" }),
  useSettingsStore: () => storeStateHolder.state,
}));

import App from "@/App.vue";
import { defaultSettings } from "@/settings";

let pageMountedCount = 0;
let pageUnmountedCount = 0;

const PageStub = defineComponent({
  setup() {
    onMounted(() => {
      pageMountedCount += 1;
    });
    onUnmounted(() => {
      pageUnmountedCount += 1;
    });
    return () => h("div", { class: "page-stub" });
  },
});

const ConfigProviderStub = defineComponent({
  template: "<div class='config-provider-stub'><slot /></div>",
});

const WatermarkStub = defineComponent({
  props: {
    content: { type: String, default: "" },
  },
  template: "<div class='watermark-stub' :data-content='content'><slot /></div>",
});

const RouterViewStub = defineComponent({
  setup() {
    return () => h(PageStub);
  },
});

const stubs = {
  "el-config-provider": ConfigProviderStub,
  "el-watermark": WatermarkStub,
  RouterView: RouterViewStub,
};

describe("App watermark wrapper", () => {
  beforeEach(() => {
    storeStateHolder.state = reactive({ showWatermark: false, theme: "light" });
    pageMountedCount = 0;
    pageUnmountedCount = 0;
  });

  it("renders router-view directly when watermark is disabled", () => {
    const wrapper = mount(App, { global: { stubs } });

    expect(wrapper.find(".watermark-stub").exists()).toBe(false);
    expect(wrapper.find("div.fixed.inset-0.pointer-events-none").exists()).toBe(false);
    expect(wrapper.findAll(".page-stub")).toHaveLength(1);
  });

  it("keeps router-view mounted across runtime watermark toggles", async () => {
    const wrapper = mount(App, { global: { stubs } });
    await nextTick();

    expect(pageMountedCount).toBe(1);
    expect(pageUnmountedCount).toBe(0);

    storeStateHolder.state.showWatermark = true;
    await nextTick();

    const overlay = wrapper.find("div.fixed.inset-0.pointer-events-none");
    expect(overlay.exists()).toBe(true);
    expect(overlay.classes()).toEqual(
      expect.arrayContaining(["fixed", "inset-0", "pointer-events-none"])
    );
    const watermark = overlay.find(".watermark-stub");

    expect(watermark.exists()).toBe(true);
    expect(watermark.attributes("data-content")).toBe(defaultSettings.watermarkContent);
    expect(wrapper.findAll(".page-stub")).toHaveLength(1);
    expect(pageMountedCount).toBe(1);
    expect(pageUnmountedCount).toBe(0);

    storeStateHolder.state.showWatermark = false;
    await nextTick();

    expect(wrapper.find("div.fixed.inset-0.pointer-events-none").exists()).toBe(false);
    expect(wrapper.findAll(".page-stub")).toHaveLength(1);
    expect(pageMountedCount).toBe(1);
    expect(pageUnmountedCount).toBe(0);
  });
});
