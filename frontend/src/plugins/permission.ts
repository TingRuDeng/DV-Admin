import NProgress from "@/utils/nprogress";
import router from "@/router";
import { usePermissionStore, useUserStore } from "@/store";
import { reportClientError } from "@/utils/client-diagnostics";
import { hasRouteAccess } from "@/utils/route-access";
import { createLogger } from "@/utils/logger";
import { AUTH_KEYS } from "@/constants";

const permissionLogger = createLogger("permission");

const whiteList = ["/login", "/oidc/callback", "/401", "/403", "/404"];

let authStorageSyncBound = false;
let routeInitEpoch = 0;
let pendingRouteInit: Promise<boolean> | null = null;

function readJwtUserId(token: string | null | undefined): string | null {
  if (!token) return null;
  const segments = token.split(".");
  if (segments.length < 2) return null;
  try {
    const normalized = segments[1].replace(/-/g, "+").replace(/_/g, "/");
    const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, "=");
    const binary = atob(padded);
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
    const payload = JSON.parse(new TextDecoder().decode(bytes)) as {
      user_id?: unknown;
      sub?: unknown;
    };
    const identity = payload.user_id ?? payload.sub;
    if (typeof identity === "string" && identity.length > 0) return identity;
    if (typeof identity === "number" && Number.isFinite(identity)) return String(identity);
    return null;
  } catch {
    return null;
  }
}

export function resetPendingRouteInit(): void {
  routeInitEpoch += 1;
  pendingRouteInit = null;
}

async function initializeDynamicRoutes(epoch: number): Promise<boolean> {
  const permissionStore = usePermissionStore();
  const userStore = useUserStore();

  try {
    const userInfoTask = userStore.userInfo?.roles?.length
      ? Promise.resolve()
      : userStore.getUserInfo();
    const routeTask = permissionStore.generateRoutes();
    const [, dynamicRoutes] = await Promise.all([userInfoTask, routeTask]);
    if (epoch !== routeInitEpoch) {
      return false;
    }

    for (const route of dynamicRoutes) {
      if (epoch !== routeInitEpoch) {
        return false;
      }
      router.addRoute(route);
    }
    return true;
  } catch (error) {
    if (epoch !== routeInitEpoch) {
      return false;
    }
    throw error;
  }
}

function ensureDynamicRoutes(): Promise<boolean> {
  if (!pendingRouteInit) {
    // 首屏并发导航共用同一次初始化，无论成功或失败都在 finally 释放以便后续重试。
    const epoch = routeInitEpoch;
    const trackedPromise = initializeDynamicRoutes(epoch).finally(() => {
      if (pendingRouteInit === trackedPromise) {
        pendingRouteInit = null;
      }
    });
    pendingRouteInit = trackedPromise;
  }
  return pendingRouteInit;
}

/**
 * 同步其他标签页的登出行为，避免本标签页继续使用已失效的登录态。
 * 幂等绑定：重复调用只注册一次 storage 监听。
 */
export function setupAuthStorageSync() {
  if (authStorageSyncBound) return;
  authStorageSyncBound = true;

  window.addEventListener("storage", async (event) => {
    if (event.storageArea !== window.localStorage) return;

    // 其他标签页切换到新令牌：同一账号的无感刷新不重置内存态，换号时才清理并重拉路由。
    if (
      event.key === AUTH_KEYS.ACCESS_TOKEN &&
      event.newValue &&
      event.newValue !== event.oldValue
    ) {
      const userStore = useUserStore();
      const previousUserId = readJwtUserId(event.oldValue);
      const nextUserId = readJwtUserId(event.newValue);
      const currentUserInfo = userStore.userInfo as
        | (typeof userStore.userInfo & { userId?: unknown })
        | undefined;
      const currentUserId = String(currentUserInfo?.userId ?? currentUserInfo?.id ?? "");
      const identityChanged =
        !previousUserId ||
        !nextUserId ||
        previousUserId !== nextUserId ||
        (currentUserId !== "" && currentUserId !== nextUserId);
      if (!identityChanged) return;

      await userStore.resetAllState({ clearStorage: false });
      if (router.currentRoute.value.path === "/oidc/callback") return;
      await router.push("/");
      return;
    }

    const accessTokenCleared = event.key === AUTH_KEYS.ACCESS_TOKEN && !event.newValue;
    if (event.key !== null && !accessTokenCleared) return;

    // 共享令牌已由发起登出的标签页删除，这里只清理本页内存，避免延迟事件覆盖新登录令牌
    await useUserStore().resetAllState({ clearStorage: false });

    const currentRoute = router.currentRoute.value;
    if (whiteList.includes(currentRoute.path)) {
      return;
    }

    await router.push(`/login?redirect=${encodeURIComponent(currentRoute.fullPath)}`);
  });
}

export function setupPermission() {
  setupAuthStorageSync();

  router.beforeEach(async (to) => {
    NProgress.start();

    try {
      // OIDC 回调不依赖本地旧令牌，直接放行避免过期令牌触发动态路由初始化把回调打断。
      if (to.path === "/oidc/callback") {
        return;
      }

      const isLoggedIn = useUserStore().isLoggedIn();

      // 未登录处理
      if (!isLoggedIn) {
        if (whiteList.includes(to.path)) {
          return;
        }

        NProgress.done();
        return `/login?redirect=${encodeURIComponent(to.fullPath)}`;
      }

      // 已登录登录页重定向
      if (to.path === "/login") {
        return { path: "/" };
      }

      const permissionStore = usePermissionStore();
      const userStore = useUserStore();

      // 动态路由生成
      if (!permissionStore.isRouteGenerated) {
        const initialized = await ensureDynamicRoutes();
        if (!initialized && !userStore.isLoggedIn()) {
          if (whiteList.includes(to.path)) {
            return;
          }
          NProgress.done();
          return `/login?redirect=${encodeURIComponent(to.fullPath)}`;
        }
        return { ...to, replace: true };
      }

      // 路由404检查
      if (to.matched.length === 0) {
        return "/404";
      }

      // 路由级权限拦截：页面准入语义由 RouteMeta.perms/roles 决定
      const canAccessRoute = hasRouteAccess(to.matched, {
        userPerms: userStore.userInfo?.perms ?? [],
        userRoles: userStore.userInfo?.roles ?? [],
      });
      if (!canAccessRoute) {
        return "/403";
      }

      // 设置页面标题
      const title = (to.params.title as string) || (to.query.title as string);
      if (title) {
        to.meta.title = title;
      }
    } catch (error) {
      // 错误处理：重置状态并跳转登录
      permissionLogger.error("路由守卫异常:", error);
      reportClientError({
        kind: "guard_error",
        message: error instanceof Error ? error.message : String(error || "路由守卫异常"),
        stack: error instanceof Error ? error.stack : undefined,
        path: to.fullPath,
        info: "beforeEach",
      });
      await useUserStore().resetAllState();
      NProgress.done();
      return "/login";
    }
  });

  router.afterEach(() => {
    NProgress.done();
  });
}
