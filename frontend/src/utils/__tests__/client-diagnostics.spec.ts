import type { App, ComponentPublicInstance } from "vue";
import type { RouteLocationNormalized, Router } from "vue-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { AuthStorage } from "@/utils/auth";
import {
  CLIENT_DIAGNOSTIC_STORAGE_KEY,
  clearClientDiagnostics,
  extractClientErrorMessage,
  getClientDiagnostics,
  recordRouteDiagnostic,
  reportClientError,
  setupClientDiagnostics,
} from "@/utils/client-diagnostics";

type FetchCall = [string, RequestInit];

let fetchMock: ReturnType<typeof vi.fn>;
let cleanup: (() => void) | undefined;

function getFetchCalls(): FetchCall[] {
  return fetchMock.mock.calls as unknown as FetchCall[];
}

function parseBody(init: RequestInit): Record<string, unknown> {
  return JSON.parse(String(init.body)) as Record<string, unknown>;
}

function createAppMock(): App {
  return { config: { errorHandler: undefined } } as unknown as App;
}

function createRouterMock() {
  let afterEachHandler:
    | ((to: RouteLocationNormalized, from: RouteLocationNormalized) => void)
    | undefined;
  const removeAfterEach = vi.fn();
  const afterEach = vi.fn(
    (handler: (to: RouteLocationNormalized, from: RouteLocationNormalized) => void) => {
      afterEachHandler = handler;
      return removeAfterEach;
    }
  );
  const router = { afterEach } as unknown as Pick<Router, "afterEach">;

  return {
    router,
    afterEach,
    removeAfterEach,
    emitAfterEach(fullPath: string) {
      const to = { fullPath, path: fullPath.split(/[?#]/, 1)[0] } as RouteLocationNormalized;
      afterEachHandler?.(to, { fullPath: "/" } as RouteLocationNormalized);
    },
  };
}

function dispatchWindowError(message: string, error: Error) {
  const event = new Event("error");
  Object.defineProperty(event, "message", { value: message });
  Object.defineProperty(event, "error", { value: error });
  window.dispatchEvent(event);
}

describe("client diagnostics", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    clearClientDiagnostics();
    fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    window.history.replaceState({}, "", "/");
  });

  afterEach(() => {
    cleanup?.();
    cleanup = undefined;
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    vi.useRealTimers();
    clearClientDiagnostics();
    localStorage.clear();
    sessionStorage.clear();
  });

  it("sessionStorage 环形缓冲最多保留 50 条、剥离 query/hash 并支持 dump/clear", () => {
    for (let index = 0; index < 60; index += 1) {
      recordRouteDiagnostic(`/route-${index}?token=secret-${index}#fragment`);
    }

    const events = window.__dvadminDiag.dump();
    expect(events).toHaveLength(50);
    expect(events[0]?.path).toBe("/route-10");
    expect(events[49]?.path).toBe("/route-59");
    expect(events.every((event) => !/[?#]/.test(event.path))).toBe(true);

    recordRouteDiagnostic("https://example.test/system/users?token=leak#hash");
    expect(window.__dvadminDiag.dump().at(-1)?.path).toBe("/system/users");
    const stored = JSON.parse(
      sessionStorage.getItem(CLIENT_DIAGNOSTIC_STORAGE_KEY) || "[]"
    ) as unknown[];
    expect(stored).toHaveLength(50);

    window.__dvadminDiag.clear();
    expect(window.__dvadminDiag.dump()).toEqual([]);
    expect(sessionStorage.getItem(CLIENT_DIAGNOSTIC_STORAGE_KEY)).toBeNull();
  });

  it("sessionStorage 不可用时降级为内存数组", () => {
    const setItemSpy = vi.spyOn(window.sessionStorage, "setItem").mockImplementation(() => {
      throw new Error("storage blocked");
    });

    recordRouteDiagnostic("/memory-only?token=secret#hash");

    expect(getClientDiagnostics()).toHaveLength(1);
    expect(window.__dvadminDiag.dump()[0]?.path).toBe("/memory-only");

    const getItemSpy = vi.spyOn(window.sessionStorage, "getItem").mockImplementation(() => {
      throw new Error("storage blocked");
    });
    expect(window.__dvadminDiag.dump()[0]?.path).toBe("/memory-only");
    getItemSpy.mockRestore();
    setItemSpy.mockRestore();
  });

  it("sessionStorage 写入配额失败后保留全部新内存事件且清理后恢复", () => {
    const staleEvents = [
      {
        ts: 1,
        kind: "route",
        path: "/stale-before-quota",
        message: "",
      },
    ];
    sessionStorage.setItem(CLIENT_DIAGNOSTIC_STORAGE_KEY, JSON.stringify(staleEvents));
    const quotaError = new Error("quota exceeded");
    quotaError.name = "QuotaExceededError";
    const setItemSpy = vi.spyOn(window.sessionStorage, "setItem").mockImplementation(() => {
      throw quotaError;
    });

    recordRouteDiagnostic("/new-event-1");
    recordRouteDiagnostic("/new-event-2");
    recordRouteDiagnostic("/new-event-3");

    const newEventPaths = getClientDiagnostics()
      .map((event) => event.path)
      .filter((path) => path.startsWith("/new-event-"));
    expect(newEventPaths).toEqual(["/new-event-1", "/new-event-2", "/new-event-3"]);

    setItemSpy.mockRestore();
    clearClientDiagnostics();
    expect(sessionStorage.getItem(CLIENT_DIAGNOSTIC_STORAGE_KEY)).toBeNull();
    expect(getClientDiagnostics()).toEqual([]);

    recordRouteDiagnostic("/after-clear");
    expect(getClientDiagnostics().map((event) => event.path)).toEqual(["/after-clear"]);
    const stored = JSON.parse(
      sessionStorage.getItem(CLIENT_DIAGNOSTIC_STORAGE_KEY) || "[]"
    ) as Array<{ path: string }>;
    expect(stored.map((event) => event.path)).toEqual(["/after-clear"]);
  });

  it("路由轨迹仅本地留痕，Vue 错误携带 recentRoutes 通过原生 fetch 上报", () => {
    const app = createAppMock();
    const routerMock = createRouterMock();
    cleanup = setupClientDiagnostics(app, routerMock.router);

    for (const path of [
      "/route-a?token=secret",
      "/route-b#hash",
      "/route-c",
      "/route-d",
      "/route-e",
      "/route-f?token=secret",
    ]) {
      routerMock.emitAfterEach(path);
    }

    expect(getFetchCalls()).toHaveLength(0);
    expect(
      window.__dvadminDiag
        .dump()
        .filter((event) => event.kind === "route")
        .map((event) => event.path)
    ).toEqual(["/route-a", "/route-b", "/route-c", "/route-d", "/route-e", "/route-f"]);

    AuthStorage.setTokens("access-token-vue", "refresh-token-vue", true);
    window.history.replaceState({}, "", "/system/users?token=secret#hash");
    const consoleErrorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    const componentInstance = {
      $options: { name: "UserPage" },
    } as unknown as ComponentPublicInstance;

    app.config.errorHandler?.(new Error("vue render failed"), componentInstance, "render function");

    expect(consoleErrorSpy).toHaveBeenCalled();
    const calls = getFetchCalls();
    expect(calls).toHaveLength(1);
    const [url, init] = calls[0];
    const baseApi = String(import.meta.env.VITE_APP_BASE_API || "").replace(/\/+$/, "");
    expect(url).toBe(`${baseApi}/api/v1/system/client-errors/`);
    expect(init.method).toBe("POST");
    expect(init.keepalive).toBe(true);
    const headers = init.headers as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer access-token-vue");
    expect(headers["Content-Type"]).toBe("application/json");
    const body = parseBody(init);
    expect(body.kind).toBe("vue_error");
    expect(String(body.message)).toContain("vue render failed");
    expect(body.path).toBe("/system/users");
    expect(body.component).toBe("UserPage");
    expect(body.info).toBe("render function");
    expect(body.recentRoutes).toEqual(["/route-b", "/route-c", "/route-d", "/route-e", "/route-f"]);
    expect(String(body.stack)).toContain("vue render failed");
    const localEvents = window.__dvadminDiag.dump();
    expect(localEvents.at(-1)?.kind).toBe("vue_error");
    expect(localEvents.at(-1)?.path).toBe("/system/users");
  });

  it("记录脚本错误与未处理 Promise 拒绝，忽略无 error 对象的资源噪声", () => {
    cleanup = setupClientDiagnostics(createAppMock(), createRouterMock().router);
    AuthStorage.setTokens("access-token-window", "refresh-token-window", true);

    const resourceEvent = new Event("error");
    Object.defineProperty(resourceEvent, "target", {
      value: document.createElement("img"),
    });
    window.dispatchEvent(resourceEvent);
    expect(getFetchCalls()).toHaveLength(0);
    expect(window.__dvadminDiag.dump()).toHaveLength(0);

    dispatchWindowError("script failed", new Error("script failed"));
    expect(getFetchCalls()).toHaveLength(1);
    expect(parseBody(getFetchCalls()[0][1]).kind).toBe("window_error");
    expect(parseBody(getFetchCalls()[0][1]).message).toBe("script failed");

    const rejectionEvent = new Event("unhandledrejection");
    Object.defineProperty(rejectionEvent, "reason", {
      value: new Error("promise failed"),
    });
    window.dispatchEvent(rejectionEvent);
    expect(getFetchCalls()).toHaveLength(2);
    expect(parseBody(getFetchCalls()[1][1]).kind).toBe("unhandled_rejection");
    expect(parseBody(getFetchCalls()[1][1]).message).toBe("promise failed");
  });

  it("非 Error rejection 对象不序列化业务数据，仅回退名称或固定文案", () => {
    expect(
      extractClientErrorMessage({
        token: "secret-token-value",
        data: { password: "secret-password-value" },
      })
    ).toBe("Non-Error rejection");
    expect(
      extractClientErrorMessage({
        name: "AxiosError",
        config: { headers: { Authorization: "Bearer secret-token-value" } },
      })
    ).toBe("AxiosError");
    expect(extractClientErrorMessage({ reason: "string reason", token: "secret" })).toBe(
      "string reason"
    );
    expect(extractClientErrorMessage({ message: "message reason", token: "secret" })).toBe(
      "message reason"
    );
  });

  it("本地缓冲与上报请求体均脱敏 URL/Cookie/Authorization/JWT 凭据", () => {
    AuthStorage.setTokens("access-token-redact", "refresh-token-redact", true);
    const jwt = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJzZWNyZXQifQ.secret-jwt-signature";

    reportClientError({
      kind: "guard_error",
      message:
        "request failed https://example.test/path?token=secret-token&state=secret-state&ok=1 Authorization=secret-auth",
      stack:
        "Error: failed\n" +
        "Cookie: sessionid=secret-cookie\n" +
        "Authorization: Bearer secret-bearer\n" +
        "Bearer secret-bearer-two\n" +
        jwt,
      component: "Component Authorization=secret-component",
      info: "token=secret-info",
      path: "/system/users?token=secret-path",
    });

    expect(getFetchCalls()).toHaveLength(1);
    const init = getFetchCalls()[0][1];
    const body = parseBody(init);
    const bodyString = String(init.body);
    const localString = JSON.stringify(window.__dvadminDiag.dump());
    for (const secret of [
      "secret-token",
      "secret-state",
      "secret-auth",
      "secret-cookie",
      "secret-bearer",
      "secret-bearer-two",
      "secret-jwt-signature",
      "secret-component",
      "secret-info",
      "secret-path",
    ]) {
      expect(bodyString).not.toContain(secret);
      expect(localString).not.toContain(secret);
    }
    expect(body.path).toBe("/system/users");
    expect(body.message).toContain("token=******");
    expect(body.message).toContain("state=******");
    expect(body.message).toContain("Authorization=******");
    expect(String(body.stack)).toContain("Cookie: ******");
    expect(String(body.stack)).toContain("Authorization: ******");
    expect(String(body.stack)).toContain("Bearer ******");
    expect(String(body.component)).toContain("Authorization=******");
    expect(String(body.info)).toContain("token=******");
    expect(JSON.stringify(window.__dvadminDiag.dump())).toContain("******");
  });

  it("Bearer 先于键值脱敏、支持 Proxy-Authorization 且普通键值保留后文", () => {
    AuthStorage.setTokens("access-token-edge", "refresh-token-edge", true);

    reportClientError({
      kind: "window_error",
      message: "token: Bearer secret-bearer while loading page",
      stack: "Proxy-Authorization: Basic secret-basic\n" + "token=secret-val while loading page",
      component: "token=secret-component while loading page",
      info: "Proxy-Authorization=Basic secret-info-basic",
      path: "/system/users",
    });

    expect(getFetchCalls()).toHaveLength(1);
    const init = getFetchCalls()[0][1];
    const body = parseBody(init);
    const bodyString = String(init.body);
    const localString = JSON.stringify(window.__dvadminDiag.dump());
    for (const secret of [
      "secret-bearer",
      "secret-basic",
      "secret-val",
      "secret-component",
      "secret-info-basic",
    ]) {
      expect(bodyString).not.toContain(secret);
      expect(localString).not.toContain(secret);
    }
    expect(String(body.message)).toContain("while loading page");
    expect(String(body.message)).toContain("token: ******");
    expect(String(body.stack)).toContain("while loading page");
    expect(String(body.stack)).toContain("Proxy-Authorization: ******");
    expect(String(body.stack)).toContain("token=****** while loading page");
    expect(body.component).toBe("token=****** while loading page");
    expect(body.info).toBe("Proxy-Authorization=******");
    expect(window.__dvadminDiag.dump().at(-1)?.message).toContain("while loading page");
  });

  it("自由文本 code/state 文案保留，URL 查询串 code/state 仍打码", () => {
    AuthStorage.setTokens("access-token-query", "refresh-token-query", true);

    reportClientError({
      kind: "window_error",
      message: "Request failed with status code: 401, state: PENDING",
      stack:
        "Error: Request failed with status code: 401, state: PENDING\n" +
        "https://example.test/callback?code=secret-code&state=secret-state&ok=1",
      component: "code: 401",
      info: "state: PENDING",
      path: "/system/users?code=secret-path-code&state=secret-path-state",
    });

    expect(getFetchCalls()).toHaveLength(1);
    const body = parseBody(getFetchCalls()[0][1]);
    const localEvents = window.__dvadminDiag.dump();
    const localString = JSON.stringify(localEvents);
    expect(body.message).toBe("Request failed with status code: 401, state: PENDING");
    expect(localEvents.at(-1)?.message).toBe(
      "Request failed with status code: 401, state: PENDING"
    );
    expect(body.component).toBe("code: 401");
    expect(body.info).toBe("state: PENDING");
    expect(String(body.stack)).toContain("Request failed with status code: 401, state: PENDING");
    expect(String(body.stack)).toContain("?code=******&state=******&ok=1");
    expect(String(body.stack)).not.toContain("secret-code");
    expect(String(body.stack)).not.toContain("secret-state");
    expect(localString).not.toContain("secret-code");
    expect(localString).not.toContain("secret-state");
    expect(body.path).toBe("/system/users");
  });

  it("任意 rejection 对象不会序列化凭据到本地缓冲与上报请求体", () => {
    cleanup = setupClientDiagnostics(createAppMock(), createRouterMock().router);
    AuthStorage.setTokens("access-token-rejection", "refresh-token-rejection", true);
    const rejectionEvent = new Event("unhandledrejection");
    Object.defineProperty(rejectionEvent, "reason", {
      value: {
        token: "secret-rejection-token",
        data: { password: "secret-rejection-password" },
      },
    });

    window.dispatchEvent(rejectionEvent);

    expect(getFetchCalls()).toHaveLength(1);
    const init = getFetchCalls()[0][1];
    const bodyString = String(init.body);
    const localString = JSON.stringify(window.__dvadminDiag.dump());
    expect(bodyString).not.toContain("secret-rejection-token");
    expect(bodyString).not.toContain("secret-rejection-password");
    expect(localString).not.toContain("secret-rejection-token");
    expect(localString).not.toContain("secret-rejection-password");
    const body = parseBody(init);
    expect(body.kind).toBe("unhandled_rejection");
    expect(body.message).toBe("Non-Error rejection");
    expect(window.__dvadminDiag.dump().at(-1)?.message).toBe("Non-Error rejection");
  });

  it("未登录只写本地缓冲不上报，登录后同一错误可正常上报", () => {
    reportClientError({
      kind: "guard_error",
      message: "guard failed",
      path: "/system/users?token=secret",
    });

    expect(getFetchCalls()).toHaveLength(0);
    expect(window.__dvadminDiag.dump().at(-1)?.message).toBe("guard failed");
    expect(window.__dvadminDiag.dump().at(-1)?.kind).toBe("guard_error");

    AuthStorage.setTokens("access-token-guard", "refresh-token-guard", true);
    reportClientError({
      kind: "guard_error",
      message: "guard failed",
      path: "/system/users?token=secret",
    });

    expect(getFetchCalls()).toHaveLength(1);
    expect(parseBody(getFetchCalls()[0][1]).path).toBe("/system/users");
  });

  it("相同 kind+path+message 30 秒内去重，超过窗口后重新上报", () => {
    AuthStorage.setTokens("access-token-dedupe", "refresh-token-dedupe", true);
    let now = 1_000_000;
    vi.spyOn(Date, "now").mockImplementation(() => now);
    const payload = {
      kind: "vue_error" as const,
      message: "same error",
      path: "/same?token=secret",
    };

    reportClientError(payload);
    expect(getFetchCalls()).toHaveLength(1);
    now += 29_999;
    reportClientError(payload);
    expect(getFetchCalls()).toHaveLength(1);
    reportClientError({ ...payload, path: "/other" });
    expect(getFetchCalls()).toHaveLength(2);
    now += 1;
    reportClientError(payload);
    expect(getFetchCalls()).toHaveLength(3);
  });

  it("单标签页 60 秒最多上报 10 条，窗口滑动后恢复", () => {
    AuthStorage.setTokens("access-token-rate", "refresh-token-rate", true);
    let now = 2_000_000;
    vi.spyOn(Date, "now").mockImplementation(() => now);

    for (let index = 0; index < 10; index += 1) {
      reportClientError({
        kind: "window_error",
        message: `rate-error-${index}`,
        path: "/rate",
      });
      now += 10;
    }
    expect(getFetchCalls()).toHaveLength(10);

    reportClientError({
      kind: "window_error",
      message: "rate-error-blocked",
      path: "/rate",
    });
    expect(getFetchCalls()).toHaveLength(10);

    now = 2_060_100;
    reportClientError({
      kind: "window_error",
      message: "rate-error-after-window",
      path: "/rate",
    });
    expect(getFetchCalls()).toHaveLength(11);
  });

  it("上报失败或 fetch 同步异常静默吞掉", async () => {
    AuthStorage.setTokens("access-token-fail", "refresh-token-fail", true);
    fetchMock.mockRejectedValueOnce(new Error("network down"));

    expect(() =>
      reportClientError({
        kind: "guard_error",
        message: "async fetch failed",
        path: "/fail",
      })
    ).not.toThrow();
    await Promise.resolve();
    await Promise.resolve();

    fetchMock.mockImplementationOnce(() => {
      throw new Error("sync fetch failed");
    });
    expect(() =>
      reportClientError({
        kind: "app_render_error",
        message: "sync fetch failed",
        path: "/fail",
      })
    ).not.toThrow();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("重复初始化复用清理函数，清理后恢复错误处理器并移除监听", () => {
    const app = createAppMock();
    const routerMock = createRouterMock();
    cleanup = setupClientDiagnostics(app, routerMock.router);
    const secondCleanup = setupClientDiagnostics(app, routerMock.router);

    expect(secondCleanup).toBe(cleanup);
    expect(routerMock.afterEach).toHaveBeenCalledTimes(1);

    cleanup();
    cleanup = undefined;
    expect(routerMock.removeAfterEach).toHaveBeenCalledTimes(1);
    expect(app.config.errorHandler).toBeUndefined();

    AuthStorage.setTokens("access-token-cleanup", "refresh-token-cleanup", true);
    dispatchWindowError("after cleanup", new Error("after cleanup"));
    expect(getFetchCalls()).toHaveLength(0);
  });
});
