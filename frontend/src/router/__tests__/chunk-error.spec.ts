import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RouteLocationNormalized, Router } from "vue-router";
import { isChunkLoadError, setupChunkErrorRecovery } from "@/router/chunk-error";
import { AuthStorage } from "@/utils/auth";
import { clearClientDiagnostics } from "@/utils/client-diagnostics";

type ErrorHandler = (
  error: unknown,
  to: RouteLocationNormalized,
  from: RouteLocationNormalized
) => void;
type AfterEachHandler = (
  to: RouteLocationNormalized,
  from: RouteLocationNormalized,
  failure?: unknown
) => void;
type BeforeEachHandler = (to: RouteLocationNormalized, from: RouteLocationNormalized) => unknown;

const originalLocation = window.location;

function createRouterMock() {
  let beforeEachHandler: BeforeEachHandler | undefined;
  let errorHandler: ErrorHandler | undefined;
  let afterEachHandler: AfterEachHandler | undefined;
  const removeBeforeEachListener = vi.fn();
  const removeErrorListener = vi.fn();
  const removeAfterEachListener = vi.fn();
  const beforeEach = vi.fn((handler: BeforeEachHandler) => {
    beforeEachHandler = handler;
    return removeBeforeEachListener;
  });
  const onError = vi.fn((handler: ErrorHandler) => {
    errorHandler = handler;
    return removeErrorListener;
  });
  const afterEach = vi.fn((handler: AfterEachHandler) => {
    afterEachHandler = handler;
    return removeAfterEachListener;
  });
  const router = { beforeEach, onError, afterEach } as unknown as Pick<
    Router,
    "beforeEach" | "onError" | "afterEach"
  >;

  return {
    router,
    beforeEach,
    onError,
    afterEach,
    removeBeforeEachListener,
    removeErrorListener,
    removeAfterEachListener,
    emitBeforeEach(fullPath: string) {
      return beforeEachHandler?.(
        { fullPath } as RouteLocationNormalized,
        { fullPath: "/" } as RouteLocationNormalized
      );
    },
    emitError(error: unknown, fullPath: string) {
      errorHandler?.(
        error,
        { fullPath } as RouteLocationNormalized,
        { fullPath: "/" } as RouteLocationNormalized
      );
    },
    emitAfterEach(fullPath: string, failure?: unknown) {
      afterEachHandler?.(
        { fullPath } as RouteLocationNormalized,
        { fullPath: "/" } as RouteLocationNormalized,
        failure
      );
    },
  };
}

function setWindowLocation(pathWithQueryHash: string, assignSpy: ReturnType<typeof vi.fn>): void {
  const url = new URL(pathWithQueryHash, "http://localhost");
  Object.defineProperty(window, "location", {
    configurable: true,
    value: {
      pathname: url.pathname,
      search: url.search,
      hash: url.hash,
      assign: assignSpy,
    },
  });
}

function dispatchVitePreloadError(error: unknown): Event {
  const event = new CustomEvent("vite:preloadError", { cancelable: true });
  Object.defineProperty(event, "payload", { value: error });
  window.dispatchEvent(event);
  return event;
}

describe("isChunkLoadError", () => {
  it("识别常见动态模块与分片加载失败错误", () => {
    expect(
      isChunkLoadError(new Error("Failed to fetch dynamically imported module: /assets/js/a.js"))
    ).toBe(true);
    expect(isChunkLoadError(new Error("Importing a module script failed."))).toBe(true);
    expect(isChunkLoadError(new Error("Unable to preload CSS for /assets/css/a.css"))).toBe(true);
    expect(
      isChunkLoadError(Object.assign(new Error("load failed"), { name: "ChunkLoadError" }))
    ).toBe(true);
    expect(
      isChunkLoadError(
        new Error("outer", {
          cause: new Error("Failed to fetch dynamically imported module: /assets/js/b.js"),
        })
      )
    ).toBe(true);
  });

  it("不把普通业务错误或普通网络错误识别为分片失败", () => {
    expect(isChunkLoadError(new Error("permission denied"))).toBe(false);
    expect(isChunkLoadError(new Error("Failed to fetch"))).toBe(false);
    expect(isChunkLoadError("Network Error")).toBe(false);
    expect(isChunkLoadError(null)).toBe(false);
  });
});

describe("setupChunkErrorRecovery", () => {
  let cleanup: (() => void) | undefined;
  let assignSpy: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    sessionStorage.clear();
    clearClientDiagnostics();
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    assignSpy = vi.fn();
    setWindowLocation("/dashboard", assignSpy);
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
  });

  afterEach(() => {
    cleanup?.();
    cleanup = undefined;
    vi.unstubAllGlobals();
    clearClientDiagnostics();
    localStorage.clear();
    Object.defineProperty(window, "location", {
      configurable: true,
      value: originalLocation,
    });
    vi.restoreAllMocks();
  });

  it("router.onError 首次触发定向刷新，同路径二次失败不循环刷新", () => {
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);
    const error = new Error(
      "Failed to fetch dynamically imported module: /assets/js/system-users.abc.js"
    );

    mock.emitError(error, "/system/users?tab=1");
    expect(assignSpy).toHaveBeenCalledTimes(1);
    expect(assignSpy).toHaveBeenCalledWith("/system/users?tab=1");

    mock.emitError(error, "/system/users?tab=1");
    expect(assignSpy).toHaveBeenCalledTimes(1);
  });

  it("vite:preloadError 无待跳转目标时按当前地址定向刷新且不重复循环", () => {
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);
    setWindowLocation("/system/roles?page=2#list", assignSpy);
    const error = new Error("Importing a module script failed.");

    const event = dispatchVitePreloadError(error);
    expect(event.defaultPrevented).toBe(true);
    expect(assignSpy).toHaveBeenCalledTimes(1);
    expect(assignSpy).toHaveBeenCalledWith("/system/roles?page=2#list");

    dispatchVitePreloadError(error);
    expect(assignSpy).toHaveBeenCalledTimes(1);
  });

  it("vite:preloadError 优先刷新到 beforeEach 记录的待跳转菜单目标并写入 DV-Admin 存储前缀", () => {
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);
    setWindowLocation("/dashboard", assignSpy);

    expect(mock.emitBeforeEach("/system/users?tab=1")).toBeUndefined();
    const event = dispatchVitePreloadError(
      new Error("Failed to fetch dynamically imported module: /assets/js/system-users.abc.js")
    );

    expect(event.defaultPrevented).toBe(true);
    expect(assignSpy).toHaveBeenCalledTimes(1);
    expect(assignSpy).toHaveBeenCalledWith("/system/users?tab=1");
    expect(
      sessionStorage.getItem("dvadmin:router-chunk-recovery:/system/users?tab=1")
    ).not.toBeNull();
  });

  it("普通非分片错误不触发刷新", () => {
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);

    mock.emitError(new Error("permission denied"), "/system/users");
    setWindowLocation("/system/roles", assignSpy);
    dispatchVitePreloadError(new Error("validation failed"));

    expect(assignSpy).not.toHaveBeenCalled();
  });

  it("导航完成后同路径在 30 秒窗口内不重复刷新，超过 TTL 后可再次恢复", () => {
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);
    const error = new Error("Unable to preload CSS for /assets/css/chunk.css");
    const nowSpy = vi.spyOn(Date, "now").mockReturnValue(1_000_000);

    mock.emitBeforeEach("/system/users");
    mock.emitAfterEach("/system/users");
    setWindowLocation("/system/users", assignSpy);
    const firstEvent = dispatchVitePreloadError(error);
    expect(firstEvent.defaultPrevented).toBe(true);
    expect(assignSpy).toHaveBeenCalledTimes(1);
    expect(assignSpy).toHaveBeenLastCalledWith("/system/users");

    // 模拟刷新回到目标页并完成导航后，页面内异步分片再次加载失败。
    setWindowLocation("/system/users", assignSpy);
    mock.emitBeforeEach("/system/users");
    mock.emitAfterEach("/system/users");
    const secondEvent = dispatchVitePreloadError(error);
    expect(secondEvent.defaultPrevented).toBe(true);
    expect(assignSpy).toHaveBeenCalledTimes(1);

    nowSpy.mockReturnValue(1_030_001);
    const thirdEvent = dispatchVitePreloadError(error);
    expect(thirdEvent.defaultPrevented).toBe(true);
    expect(assignSpy).toHaveBeenCalledTimes(2);
    expect(assignSpy).toHaveBeenLastCalledWith("/system/users");
  });

  it("重复注册复用同一个清理函数并可移除全部监听", () => {
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);
    const secondCleanup = setupChunkErrorRecovery(mock.router);

    expect(secondCleanup).toBe(cleanup);
    expect(mock.beforeEach).toHaveBeenCalledTimes(1);
    expect(mock.onError).toHaveBeenCalledTimes(1);
    expect(mock.afterEach).toHaveBeenCalledTimes(1);

    cleanup();
    cleanup = undefined;
    expect(mock.removeBeforeEachListener).toHaveBeenCalledTimes(1);
    expect(mock.removeErrorListener).toHaveBeenCalledTimes(1);
    expect(mock.removeAfterEachListener).toHaveBeenCalledTimes(1);
    expect(sessionStorage.length).toBe(0);

    setWindowLocation("/system/users", assignSpy);
    dispatchVitePreloadError(new Error("Failed to fetch dynamically imported module: /x.js"));
    expect(assignSpy).not.toHaveBeenCalled();
  });

  it("分片恢复与停止循环刷新时均上报 chunk_error 且保留 keepalive", () => {
    AuthStorage.setTokens("chunk-access-token", "chunk-refresh-token", true);
    const fetchMock = vi.mocked(fetch);
    const mock = createRouterMock();
    cleanup = setupChunkErrorRecovery(mock.router);

    mock.emitError(
      new Error("Failed to fetch dynamically imported module: /assets/js/system-users.abc.js"),
      "/system/users?token=secret"
    );
    expect(assignSpy).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toContain("/api/v1/system/client-errors/");
    expect(init?.method).toBe("POST");
    expect(init?.keepalive).toBe(true);
    const firstBody = JSON.parse(String(init?.body)) as Record<string, unknown>;
    expect(firstBody.kind).toBe("chunk_error");
    expect(firstBody.path).toBe("/system/users");
    expect(firstBody.info).toBe("recovery_reload");

    mock.emitError(new Error("Importing a module script failed."), "/system/users?token=secret");
    expect(assignSpy).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    const secondInit = fetchMock.mock.calls[1][1];
    const secondBody = JSON.parse(String(secondInit?.body)) as Record<string, unknown>;
    expect(secondBody.kind).toBe("chunk_error");
    expect(secondBody.info).toBe("recovery_limit");
  });
});
