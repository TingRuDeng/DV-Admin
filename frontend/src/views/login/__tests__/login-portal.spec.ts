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

describe("登录页企业门户布局", () => {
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

  it("renders the DV-Admin hero and authentication panel in the two-column portal", async () => {
    const wrapper = mount(LoginPage, {
      global: { plugins: [createPinia()], stubs: portalStubs },
    });
    await flushPromises();
    await nextTick();

    expect(wrapper.find(".ff-login-page__slab--portal").exists()).toBe(true);
    expect(wrapper.find(".ff-login-page__hero").exists()).toBe(true);
    expect(wrapper.find(".ff-login-page__panel").exists()).toBe(true);

    expect(wrapper.find(".ff-login-page__brand-name").text()).toBe("DV-Admin");
    expect(wrapper.find(".ff-login-page__logo").exists()).toBe(true);
    expect(wrapper.find(".ff-login-page__eyebrow").text()).toBe(
      translate("login.portal.hero.eyebrow")
    );
    expect(wrapper.find(".ff-login-page__hero-title").text()).toBe(defaultSettings.title);
    expect(wrapper.find(".ff-login-page__hero-description").text()).toBe(
      translate("login.portal.hero.description")
    );
    expect(wrapper.findAll(".ff-login-page__highlight")).toHaveLength(3);
    expect(wrapper.findAll(".ff-login-page__highlight").map((item) => item.text())).toEqual([
      "角色权限与数据范围控制",
      "双后端兼容与统一接口契约",
      "模块化管理台与审计日志",
    ]);
    expect(wrapper.find(".ff-login-page__hero-meta").text()).toBe(
      `DV-Admin · v${defaultSettings.version}`
    );
    expect(wrapper.find(".ff-login-page__welcome").text()).toBe("欢迎登录");
    expect(wrapper.find(".ff-login-page__subtitle").text()).toBe(translate("login.subtitle"));
    expect(wrapper.find(".ff-login-page__panel .login-form-stub").exists()).toBe(true);
  });

  it("switches the authentication form inside the right-hand panel", async () => {
    const wrapper = mount(LoginPage, {
      global: { plugins: [createPinia()], stubs: portalStubs },
    });
    await flushPromises();
    await nextTick();

    await wrapper.find(".ff-login-page__panel .login-form-stub").trigger("click");
    await nextTick();
    expect(wrapper.find(".ff-login-page__panel .register-form-stub").exists()).toBe(true);
    expect(wrapper.find(".ff-login-page__panel .login-form-stub").exists()).toBe(false);
    expect(wrapper.find(".ff-login-page__panel").exists()).toBe(true);

    await wrapper.find(".ff-login-page__panel .register-form-stub").trigger("click");
    await nextTick();
    expect(wrapper.find(".ff-login-page__panel .reset-form-stub").exists()).toBe(true);

    await wrapper.find(".ff-login-page__panel .reset-form-stub").trigger("click");
    await nextTick();
    expect(wrapper.find(".ff-login-page__panel .login-form-stub").exists()).toBe(true);
  });
});
