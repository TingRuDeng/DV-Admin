import { flushPromises, mount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { nextTick } from "vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import zhCnLocale from "@/lang/package/zh-cn.json";
import { defaultSettings } from "@/settings";
import LoginPage from "../index.vue";

vi.mock("../components/Login.vue", async () => {
  const { defineComponent } = await import("vue");
  return {
    default: defineComponent({
      name: "LoginFormStub",
      template: '<div class="login-form-stub" />',
    }),
  };
});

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

const portalStubs = {
  CommonWrapper: { template: "<div><slot /></div>" },
  DarkModeSwitch: true,
  LangSelect: true,
  "el-tooltip": { template: "<div><slot /></div>" },
};

describe("登录页单栏卡片布局", () => {
  beforeEach(() => {
    window.localStorage.clear();
    window.sessionStorage.clear();
    vi.stubGlobal("useI18n", () => ({ t: translate }));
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

  it("renders the login form directly without register or password reset switches", async () => {
    const wrapper = mount(LoginPage, {
      global: { plugins: [createPinia()], stubs: portalStubs },
    });
    await flushPromises();
    await nextTick();

    expect(wrapper.findAll(".ff-login-page__slab .login-form-stub")).toHaveLength(1);
    expect(wrapper.find(".register-form-stub").exists()).toBe(false);
    expect(wrapper.find(".reset-form-stub").exists()).toBe(false);
    expect(wrapper.find(".ff-login-page__slab .login-form-stub").exists()).toBe(true);
  });
});
