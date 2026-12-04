import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { onBeforeUnmount, onMounted } from "vue";
import AuthAPI from "@/api/auth-api";
import { STORAGE_KEYS } from "@/constants";
import { isOidcEnabled, navigateToProvider } from "../../oidc-flow";
import OidcLoginButton from "../OidcLoginButton.vue";

vi.mock("@/api/auth-api", () => ({ default: { oidcAuthorize: vi.fn() } }));
vi.mock("@/utils/logger", () => ({ createLogger: () => ({ error: vi.fn() }) }));
vi.mock("../../oidc-flow", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../oidc-flow")>()),
  navigateToProvider: vi.fn(),
}));

const route = { query: {} as Record<string, unknown> };

function renderButton() {
  return mount(OidcLoginButton, {
    global: {
      stubs: {
        ElButton: {
          props: { loading: Boolean },
          emits: ["click"],
          template: `<button :aria-busy="loading" @click="$emit('click')"><slot /></button>`,
        },
      },
    },
  });
}

beforeEach(() => {
  vi.stubGlobal("useI18n", () => ({ t: (key: string) => key }));
  vi.stubGlobal("useRoute", () => route);
  vi.stubGlobal("onMounted", onMounted);
  vi.stubGlobal("onBeforeUnmount", onBeforeUnmount);
  route.query = {};
  sessionStorage.clear();
  vi.mocked(AuthAPI.oidcAuthorize).mockReset();
  vi.mocked(navigateToProvider).mockReset();
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe("单点登录入口", () => {
  it("只有显式开启时才启用", () => {
    expect(isOidcEnabled({ VITE_OIDC_ENABLED: "true" })).toBe(true);
    expect(isOidcEnabled({ VITE_OIDC_ENABLED: "false" })).toBe(false);
    expect(isOidcEnabled({})).toBe(false);
  });

  it("未开启时显示置灰按钮（不可点击）", () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "false");
    const wrapper = renderButton();
    // 按钮仍然渲染，但处于 disabled 状态
    expect(wrapper.find("button").exists()).toBe(true);
    expect(wrapper.find("button").attributes("disabled")).toBeDefined();
  });

  it("按钮文字优先使用环境变量，默认使用 i18n 文案", () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "true");
    vi.stubEnv("VITE_OIDC_PROVIDER_NAME", "");
    expect(renderButton().get("button").text()).toBe("login.oidcProvider");
    vi.stubEnv("VITE_OIDC_PROVIDER_NAME", "Keycloak");
    expect(renderButton().get("button").text()).toBe("Keycloak");
  });

  it("点击后保存 state、流程密钥和安全跳转地址，再跳转到身份提供方", async () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "true");
    route.query = { redirect: "/system/users?page=2" };
    vi.mocked(AuthAPI.oidcAuthorize).mockResolvedValue({
      authorizationUrl: "https://idp.example/authorize?state=s1",
      state: "s1",
      flowSecret: "secret-1",
    });

    const wrapper = renderButton();
    await wrapper.get("button").trigger("click");
    await flushPromises();

    expect(JSON.parse(sessionStorage.getItem(STORAGE_KEYS.OIDC_FLOW)!)).toEqual({
      state: "s1",
      flowSecret: "secret-1",
      redirect: "/system/users?page=2",
    });
    expect(navigateToProvider).toHaveBeenCalledWith("https://idp.example/authorize?state=s1");
  });

  it("外部跳转地址回退为首页，发起失败时恢复按钮且不跳转", async () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "true");
    route.query = { redirect: "https://evil.example" };
    vi.mocked(AuthAPI.oidcAuthorize)
      .mockResolvedValueOnce({
        authorizationUrl: "https://idp.example/a",
        state: "s",
        flowSecret: "f",
      })
      .mockRejectedValueOnce(new Error("未启用单点登录"));

    const wrapper = renderButton();
    await wrapper.get("button").trigger("click");
    await flushPromises();
    expect(JSON.parse(sessionStorage.getItem(STORAGE_KEYS.OIDC_FLOW)!).redirect).toBe("/");

    // 成功跳转后组件保持加载态；用户返回页面后重新挂载再发起失败重试。
    wrapper.unmount();
    vi.mocked(navigateToProvider).mockClear();
    const retryWrapper = renderButton();
    await retryWrapper.get("button").trigger("click");
    await flushPromises();
    expect(navigateToProvider).not.toHaveBeenCalled();
    expect(retryWrapper.get("button").attributes("aria-busy")).toBe("false");
  });

  it("从 BFCache 恢复后解除加载态并允许重新点击", async () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "true");
    type AuthorizeResult = Awaited<ReturnType<typeof AuthAPI.oidcAuthorize>>;
    let resolveAuthorize!: (value: AuthorizeResult) => void;
    const pending = new Promise<AuthorizeResult>((resolve) => {
      resolveAuthorize = resolve;
    });
    vi.mocked(AuthAPI.oidcAuthorize).mockReturnValue(pending);

    const wrapper = renderButton();
    await wrapper.get("button").trigger("click");
    await flushPromises();
    expect(wrapper.get("button").attributes("aria-busy")).toBe("true");

    const pageShowEvent = new Event("pageshow");
    Object.defineProperty(pageShowEvent, "persisted", { value: true });
    window.dispatchEvent(pageShowEvent);
    await flushPromises();
    expect(wrapper.get("button").attributes("aria-busy")).toBe("false");

    await wrapper.get("button").trigger("click");
    await flushPromises();
    expect(AuthAPI.oidcAuthorize).toHaveBeenCalledTimes(2);

    resolveAuthorize({
      authorizationUrl: "https://idp.example/authorize",
      state: "s",
      flowSecret: "f",
    });
    await flushPromises();
    wrapper.unmount();
  });

  it("加载中重复点击不会二次发起授权请求", async () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "true");
    type AuthorizeResult = Awaited<ReturnType<typeof AuthAPI.oidcAuthorize>>;
    const pending = new Promise<AuthorizeResult>(() => undefined);
    vi.mocked(AuthAPI.oidcAuthorize).mockReturnValue(pending);

    const wrapper = renderButton();
    await wrapper.get("button").trigger("click");
    await wrapper.get("button").trigger("click");
    await flushPromises();

    expect(AuthAPI.oidcAuthorize).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });

  it("授权返回前卸载后不再保存流程或跳转，并移除 pageshow 监听", async () => {
    vi.stubEnv("VITE_OIDC_ENABLED", "true");
    type AuthorizeResult = Awaited<ReturnType<typeof AuthAPI.oidcAuthorize>>;
    let resolveAuthorize!: (value: AuthorizeResult) => void;
    const pending = new Promise<AuthorizeResult>((resolve) => {
      resolveAuthorize = resolve;
    });
    vi.mocked(AuthAPI.oidcAuthorize).mockReturnValue(pending);
    const addSpy = vi.spyOn(window, "addEventListener");
    const removeSpy = vi.spyOn(window, "removeEventListener");

    const wrapper = renderButton();
    const addedHandler = addSpy.mock.calls.find(([type]) => type === "pageshow")?.[1];
    await wrapper.get("button").trigger("click");
    wrapper.unmount();
    const removedHandler = removeSpy.mock.calls.find(([type]) => type === "pageshow")?.[1];

    expect(addedHandler).toBeDefined();
    expect(removedHandler).toBe(addedHandler);

    resolveAuthorize({
      authorizationUrl: "https://idp.example/authorize",
      state: "s",
      flowSecret: "f",
    });
    await flushPromises();
    expect(navigateToProvider).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(STORAGE_KEYS.OIDC_FLOW)).toBeNull();

    addSpy.mockRestore();
    removeSpy.mockRestore();
  });
});
