import { flushPromises, mount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { defineComponent, nextTick, shallowRef } from "vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import zhCnLocale from "@/lang/package/zh-cn.json";
import { defaultSettings } from "@/settings";
import LoginPage from "../index.vue";

type TranslationNode = Record<string, unknown>;

function translate(key: string) {
  const value = key
    .split(".")
    .reduce<unknown>(
      (node, part) =>
        node && typeof node === "object" ? (node as TranslationNode)[part] : undefined,
      zhCnLocale
    );

  return typeof value === "string" ? value : key;
}

function createFormStub(name: string, next: string) {
  return defineComponent({
    name,
    props: { modelValue: { type: String, default: "" } },
    emits: ["update:modelValue"],
    template: `<button type="button" class="${name}" @click="$emit('update:modelValue', '${next}')">
      ${name}
    </button>`,
  });
}

const formStubs = [
  createFormStub("login-form-stub", "register"),
  createFormStub("register-form-stub", "resetPwd"),
  createFormStub("reset-form-stub", "login"),
];

const portalStubs = {
  CommonWrapper: { template: "<div><slot /></div>" },
  DarkModeSwitch: true,
  LangSelect: true,
  "el-tooltip": { template: "<div><slot /></div>" },
};

describe("登录页单栏卡片布局", () => {
  let asyncComponentIndex = 0;

  beforeEach(() => {
    asyncComponentIndex = 0;
    window.localStorage.clear();
    window.sessionStorage.clear();
    vi.stubGlobal("useI18n", () => ({ t: translate }));
    vi.stubGlobal("shallowRef", shallowRef);
    vi.stubGlobal("defineAsyncComponent", () => {
      const component = formStubs[asyncComponentIndex % formStubs.length];
      asyncComponentIndex += 1;
      return component;
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("renders a restrained single-column login card without portal copy", async () => {
    const wrapper = mount(LoginPage, {
      global: { plugins: [createPinia()], stubs: portalStubs },
    });
    await flushPromises();
    await nextTick();

    const slabs = wrapper.findAll(".ff-login-page__slab");
    expect(slabs).toHaveLength(1);
    expect(slabs[0].classes()).toEqual(["ff-login-page__slab"]);
    expect(wrapper.find(".ff-login-page__hero").exists()).toBe(false);
    expect(wrapper.find(".ff-login-page__highlight").exists()).toBe(false);
    expect(wrapper.find(".ff-login-page__subtitle").exists()).toBe(false);

    const main = wrapper.find("main");
    expect(main.attributes("aria-labelledby")).toBe("login-page-title");

    const brand = wrapper.find(".ff-login-page__brand");
    expect(brand.find(".ff-login-page__logo").exists()).toBe(true);

    const title = brand.find(".ff-login-page__title");
    expect(title.element.tagName).toBe("H1");
    expect(title.attributes("id")).toBe("login-page-title");
    expect(title.text()).toBe(defaultSettings.title);

    expect(wrapper.find("footer.ff-login-page__version").text()).toBe(
      `v${defaultSettings.version}`
    );
    expect(main.find(".ff-login-page__slab .login-form-stub").exists()).toBe(true);
  });

  it("switches the authentication form inside the single card", async () => {
    const wrapper = mount(LoginPage, {
      global: { plugins: [createPinia()], stubs: portalStubs },
    });
    await flushPromises();
    await nextTick();

    await wrapper.find(".ff-login-page__slab .login-form-stub").trigger("click");
    await nextTick();
    expect(wrapper.find(".ff-login-page__slab .register-form-stub").exists()).toBe(true);
    expect(wrapper.find(".ff-login-page__slab .login-form-stub").exists()).toBe(false);

    await wrapper.find(".ff-login-page__slab .register-form-stub").trigger("click");
    await nextTick();
    expect(wrapper.find(".ff-login-page__slab .reset-form-stub").exists()).toBe(true);

    await wrapper.find(".ff-login-page__slab .reset-form-stub").trigger("click");
    await nextTick();
    expect(wrapper.find(".ff-login-page__slab .login-form-stub").exists()).toBe(true);
  });
});
