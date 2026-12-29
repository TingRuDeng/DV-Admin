import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthStorage } from "@/utils/auth";

const mocks = vi.hoisted(() => ({
  resetAllState: vi.fn<() => Promise<void>>(),
  push: vi.fn<(path: string) => Promise<void>>(),
  notification: vi.fn(),
  currentRoute: {
    value: {
      path: "/system/user",
      fullPath: "/system/user?page=2",
      query: {} as Record<string, string | string[]>,
    },
  },
}));

vi.mock("@/router", () => ({
  default: {
    currentRoute: mocks.currentRoute,
    push: mocks.push,
  },
}));

vi.mock("@/store/modules/user-store", () => ({
  useUserStoreHook: () => ({
    resetAllState: mocks.resetAllState,
  }),
}));

vi.mock("@/utils/logger", () => ({
  createLogger: () => ({ error: vi.fn() }),
}));

import { redirectToLogin } from "@/utils/auth";

describe("redirectToLogin", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    localStorage.clear();
    sessionStorage.clear();
    mocks.currentRoute.value = {
      path: "/system/user",
      fullPath: "/system/user?page=2",
      query: {},
    };
    mocks.resetAllState.mockImplementation(async () => {
      AuthStorage.clearAuth();
    });
    mocks.push.mockResolvedValue();
    vi.stubGlobal("ElNotification", mocks.notification);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("deduplicates concurrent redirects and immediately clears stale credentials", async () => {
    AuthStorage.setTokens("old-token", "old-refresh", true);

    const first = redirectToLogin("登录已过期");
    const second = redirectToLogin("另一个并发失效");

    expect(second).toBe(first);
    expect(mocks.resetAllState).toHaveBeenCalledTimes(1);
    expect(AuthStorage.getAccessToken()).toBe("");

    await vi.advanceTimersByTimeAsync(1500);
    await first;

    expect(mocks.notification).toHaveBeenCalledTimes(1);
    expect(mocks.push).toHaveBeenCalledTimes(1);
    expect(mocks.push).toHaveBeenCalledWith(
      `/login?redirect=${encodeURIComponent("/system/user?page=2")}`
    );
  });

  it("does not push login when a new session is created during the delay", async () => {
    AuthStorage.setTokens("old-token", "old-refresh", true);

    const promise = redirectToLogin("登录已过期");
    await Promise.resolve();
    expect(AuthStorage.getAccessToken()).toBe("");

    AuthStorage.setTokens("fresh-token", "fresh-refresh", true);
    await vi.advanceTimersByTimeAsync(1500);
    await promise;

    expect(mocks.push).not.toHaveBeenCalled();
  });

  it("reuses existing redirect query when already on the login page", async () => {
    mocks.currentRoute.value = {
      path: "/login",
      fullPath: "/login?redirect=%2Fsystem%2Frole",
      query: { redirect: "/system/role" },
    };

    const promise = redirectToLogin("登录已过期");
    await vi.advanceTimersByTimeAsync(1500);
    await promise;

    expect(mocks.push).toHaveBeenCalledWith(
      `/login?redirect=${encodeURIComponent("/system/role")}`
    );
  });
});
