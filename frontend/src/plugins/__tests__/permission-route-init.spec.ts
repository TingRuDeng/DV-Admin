import { flushPromises } from "@vue/test-utils";
import { setActivePinia } from "pinia";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import type { RouteVO, UserInfo } from "@/api/auth-api";

vi.mock("@/api/auth-api", () => ({
  default: {
    getInfo: vi.fn(),
    getRoutes: vi.fn(),
    login: vi.fn(),
    logout: vi.fn(),
    refreshToken: vi.fn(),
  },
}));

vi.mock("@/router", async () => {
  const { createMemoryHistory, createRouter } = await import("vue-router");
  const constantRoutes = [
    { path: "/", redirect: "/login" },
    { path: "/login", component: { render: () => null } },
    { path: "/401", component: { render: () => null } },
    { path: "/403", component: { render: () => null } },
    { path: "/404", component: { render: () => null } },
  ];
  const router = createRouter({
    history: createMemoryHistory(),
    routes: constantRoutes,
  });
  return { default: router, constantRoutes };
});

vi.mock("@/plugins/realtime", () => ({
  cleanupRealtimeConnections: vi.fn(),
}));

import router, { constantRoutes } from "@/router";
import AuthAPI from "@/api/auth-api";
import { setupPermission } from "@/plugins/permission";
import { store as piniaStore } from "@/store";
import { usePermissionStore } from "@/store/modules/permission-store";
import { useUserStore } from "@/store/modules/user-store";
import { AuthStorage } from "@/utils/auth";
import { clearClientDiagnostics } from "@/utils/client-diagnostics";

const backendRoutes: RouteVO[] = [
  {
    path: "/target-a",
    name: "TargetA",
    component: "dashboard/index",
    meta: { title: "A" },
    children: [],
  },
  {
    path: "/target-b",
    name: "TargetB",
    component: "dashboard/index",
    meta: { title: "B" },
    children: [],
  },
  {
    path: "/target-c",
    name: "TargetC",
    component: "dashboard/index",
    meta: { title: "C" },
    children: [],
  },
];

function createDeferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function setLoggedInTokens(suffix = "1") {
  AuthStorage.setTokens(`access-token-${suffix}`, `refresh-token-${suffix}`, true);
}

async function resetRouterLocation() {
  setActivePinia(piniaStore);
  await useUserStore().resetAllState();
  await router.replace("/login");

  const constantRouteNames = new Set(constantRoutes.map((route) => route.name).filter(Boolean));
  router.getRoutes().forEach((route) => {
    if (typeof route.name === "string" && !constantRouteNames.has(route.name)) {
      router.removeRoute(route.name);
    }
  });
}

describe("permission 动态路由初始化单飞", () => {
  beforeAll(() => {
    setActivePinia(piniaStore);
    setupPermission();
  });

  beforeEach(async () => {
    vi.clearAllMocks();
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    localStorage.clear();
    sessionStorage.clear();
    clearClientDiagnostics();
    await resetRouterLocation();
    setLoggedInTokens();

    vi.mocked(AuthAPI.getInfo).mockResolvedValue({ roles: ["ROOT"], perms: [] });
    vi.mocked(AuthAPI.getRoutes).mockResolvedValue(backendRoutes);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("并发导航共享同一次初始化并落到最后一次目标路由", async () => {
    const userInfoDeferred = createDeferred<UserInfo>();
    const routesDeferred = createDeferred<RouteVO[]>();
    vi.mocked(AuthAPI.getInfo).mockImplementation(() => userInfoDeferred.promise);
    vi.mocked(AuthAPI.getRoutes).mockImplementation(() => routesDeferred.promise);
    const addRouteSpy = vi.spyOn(router, "addRoute");

    const navigations = [
      router.push("/target-a"),
      router.push("/target-b"),
      router.push("/target-c"),
    ];
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);
    expect(addRouteSpy).not.toHaveBeenCalled();

    userInfoDeferred.resolve({ roles: ["ROOT"], perms: [] });
    await flushPromises();

    expect(addRouteSpy).not.toHaveBeenCalled();
    routesDeferred.resolve(backendRoutes);
    await Promise.allSettled(navigations);
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);
    expect(addRouteSpy).toHaveBeenCalledTimes(backendRoutes.length);
    expect(useUserStore().userInfo.roles).toEqual(["ROOT"]);
    expect(usePermissionStore().isRouteGenerated).toBe(true);
    expect(usePermissionStore().routes).toHaveLength(constantRoutes.length + backendRoutes.length);
    expect(router.currentRoute.value.path).toBe("/target-c");
  });

  it("初始化失败后重置状态并可在再次尝试时重新初始化", async () => {
    vi.mocked(AuthAPI.getRoutes)
      .mockRejectedValueOnce(new Error("路由接口暂时不可用"))
      .mockResolvedValueOnce(backendRoutes);

    await router.push("/target-a");
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);
    const reportCalls = vi
      .mocked(fetch)
      .mock.calls.filter(([url]) => String(url).includes("/system/client-errors/"));
    expect(reportCalls).toHaveLength(1);
    const reportInit = reportCalls[0][1];
    expect(reportInit?.method).toBe("POST");
    expect(reportInit?.keepalive).toBe(true);
    const reportBody = JSON.parse(String(reportInit?.body)) as Record<string, unknown>;
    expect(reportBody.kind).toBe("guard_error");
    expect(reportBody.path).toBe("/target-a");
    expect(useUserStore().isLoggedIn()).toBe(false);
    expect(useUserStore().userInfo.roles).toEqual([]);
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(router.currentRoute.value.path).toBe("/login");

    setLoggedInTokens("2");
    await router.push("/target-b");
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(2);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(2);
    expect(useUserStore().userInfo.roles).toEqual(["ROOT"]);
    expect(usePermissionStore().isRouteGenerated).toBe(true);
    expect(router.currentRoute.value.path).toBe("/target-b");
  });

  it("重置期间旧 getUserInfo 结果不写回且不注册旧路由，重新登录后可初始化", async () => {
    const oldUserInfoDeferred = createDeferred<UserInfo>();
    const oldRoutesDeferred = createDeferred<RouteVO[]>();
    vi.mocked(AuthAPI.getInfo).mockImplementationOnce(() => oldUserInfoDeferred.promise);
    vi.mocked(AuthAPI.getRoutes).mockImplementationOnce(() => oldRoutesDeferred.promise);
    const addRouteSpy = vi.spyOn(router, "addRoute");

    const oldNavigation = router.push("/target-a");
    await flushPromises();
    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);

    await useUserStore().resetAllState();
    oldUserInfoDeferred.resolve({ roles: ["ROOT"], perms: ["old:perm"] });
    await flushPromises();

    expect(useUserStore().userInfo).toMatchObject({ roles: [], perms: [] });
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.hasRoute("TargetB")).toBe(false);
    expect(router.hasRoute("TargetC")).toBe(false);

    oldRoutesDeferred.resolve(backendRoutes);
    await Promise.allSettled([oldNavigation]);
    await flushPromises();

    expect(useUserStore().userInfo).toMatchObject({ roles: [], perms: [] });
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.currentRoute.value.path).toBe("/login");

    setLoggedInTokens("new");
    await router.push("/target-b");
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(2);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(2);
    expect(addRouteSpy).toHaveBeenCalledTimes(backendRoutes.length);
    expect(useUserStore().userInfo.roles).toEqual(["ROOT"]);
    expect(usePermissionStore().isRouteGenerated).toBe(true);
    expect(router.currentRoute.value.path).toBe("/target-b");
  });

  it("重置期间旧 generateRoutes 结果不写回且不注册旧路由，重新登录后可初始化", async () => {
    const oldUserInfoDeferred = createDeferred<UserInfo>();
    const oldRoutesDeferred = createDeferred<RouteVO[]>();
    vi.mocked(AuthAPI.getInfo).mockImplementationOnce(() => oldUserInfoDeferred.promise);
    vi.mocked(AuthAPI.getRoutes).mockImplementationOnce(() => oldRoutesDeferred.promise);
    const addRouteSpy = vi.spyOn(router, "addRoute");

    const oldNavigation = router.push("/target-a");
    await flushPromises();
    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);

    await useUserStore().resetAllState();
    oldRoutesDeferred.resolve(backendRoutes);
    await flushPromises();

    expect(useUserStore().userInfo).toMatchObject({ roles: [], perms: [] });
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.hasRoute("TargetB")).toBe(false);
    expect(router.hasRoute("TargetC")).toBe(false);

    oldUserInfoDeferred.resolve({ roles: ["ROOT"], perms: ["old:perm"] });
    await Promise.allSettled([oldNavigation]);
    await flushPromises();

    expect(useUserStore().userInfo).toMatchObject({ roles: [], perms: [] });
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.currentRoute.value.path).toBe("/login");

    setLoggedInTokens("new");
    await router.push("/target-c");
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(2);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(2);
    expect(addRouteSpy).toHaveBeenCalledTimes(backendRoutes.length);
    expect(useUserStore().userInfo.roles).toEqual(["ROOT"]);
    expect(usePermissionStore().isRouteGenerated).toBe(true);
    expect(router.currentRoute.value.path).toBe("/target-c");
  });

  it("用户信息先失败时，晚到的路由结果不污染状态也不注册路由", async () => {
    const routesDeferred = createDeferred<RouteVO[]>();
    vi.mocked(AuthAPI.getInfo).mockRejectedValueOnce(new Error("用户信息接口暂时不可用"));
    vi.mocked(AuthAPI.getRoutes).mockImplementationOnce(() => routesDeferred.promise);
    const addRouteSpy = vi.spyOn(router, "addRoute");

    const navigation = router.push("/target-a");
    await flushPromises();
    await navigation;

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);
    expect(useUserStore().isLoggedIn()).toBe(false);
    expect(useUserStore().userInfo.roles).toEqual([]);
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.currentRoute.value.path).toBe("/login");

    routesDeferred.resolve(backendRoutes);
    await flushPromises();

    expect(useUserStore().userInfo.roles).toEqual([]);
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.currentRoute.value.path).toBe("/login");
  });

  it("路由先失败时，晚到的用户信息不污染状态也不注册路由", async () => {
    const userInfoDeferred = createDeferred<UserInfo>();
    vi.mocked(AuthAPI.getInfo).mockImplementationOnce(() => userInfoDeferred.promise);
    vi.mocked(AuthAPI.getRoutes).mockRejectedValueOnce(new Error("路由接口暂时不可用"));
    const addRouteSpy = vi.spyOn(router, "addRoute");

    const navigation = router.push("/target-a");
    await flushPromises();
    await navigation;

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);
    expect(useUserStore().isLoggedIn()).toBe(false);
    expect(useUserStore().userInfo.roles).toEqual([]);
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.currentRoute.value.path).toBe("/login");

    userInfoDeferred.resolve({ roles: ["ROOT"], perms: ["stale:perm"] });
    await flushPromises();

    expect(useUserStore().userInfo).toMatchObject({ roles: [], perms: [] });
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.currentRoute.value.path).toBe("/login");
  });

  it("初始化途中 resetAllState 时两个晚到响应均不写回且重新登录后可初始化", async () => {
    const userInfoDeferred = createDeferred<UserInfo>();
    const routesDeferred = createDeferred<RouteVO[]>();
    vi.mocked(AuthAPI.getInfo).mockImplementationOnce(() => userInfoDeferred.promise);
    vi.mocked(AuthAPI.getRoutes).mockImplementationOnce(() => routesDeferred.promise);
    const addRouteSpy = vi.spyOn(router, "addRoute");

    const oldNavigation = router.push("/target-a");
    await flushPromises();
    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(1);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(1);

    await useUserStore().resetAllState();
    userInfoDeferred.resolve({ roles: ["ROOT"], perms: ["old:perm"] });
    routesDeferred.resolve(backendRoutes);
    await Promise.allSettled([oldNavigation]);
    await flushPromises();

    expect(useUserStore().userInfo).toMatchObject({ roles: [], perms: [] });
    expect(usePermissionStore().isRouteGenerated).toBe(false);
    expect(usePermissionStore().routes).toEqual(constantRoutes);
    expect(addRouteSpy).not.toHaveBeenCalled();
    expect(router.hasRoute("TargetA")).toBe(false);
    expect(router.hasRoute("TargetB")).toBe(false);
    expect(router.hasRoute("TargetC")).toBe(false);
    expect(router.currentRoute.value.path).toBe("/login");

    setLoggedInTokens("new");
    await router.push("/target-b");
    await flushPromises();

    expect(AuthAPI.getInfo).toHaveBeenCalledTimes(2);
    expect(AuthAPI.getRoutes).toHaveBeenCalledTimes(2);
    expect(addRouteSpy).toHaveBeenCalledTimes(backendRoutes.length);
    expect(useUserStore().userInfo.roles).toEqual(["ROOT"]);
    expect(usePermissionStore().isRouteGenerated).toBe(true);
    expect(router.currentRoute.value.path).toBe("/target-b");
  });
});
