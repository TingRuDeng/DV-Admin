import type { RouteRecordRaw } from "vue-router";
import NProgress from "@/utils/nprogress";
import router from "@/router";
import { usePermissionStore, useUserStore } from "@/store";
import { hasRouteAccess } from "@/utils/route-access";
import { createLogger } from "@/utils/logger";
import { AUTH_KEYS } from "@/constants";

const permissionLogger = createLogger("permission");

const whiteList = ["/login", "/oidc/callback", "/401", "/403", "/404"];

let authStorageSyncBound = false;

/**
 * 同步其他标签页的登出行为，避免本标签页继续使用已失效的登录态。
 * 幂等绑定：重复调用只注册一次 storage 监听。
 */
export function setupAuthStorageSync() {
  if (authStorageSyncBound) return;
  authStorageSyncBound = true;

  window.addEventListener("storage", async (event) => {
    if (event.storageArea !== window.localStorage) return;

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
        if (!userStore.userInfo?.roles?.length) {
          await userStore.getUserInfo();
        }

        const dynamicRoutes = await permissionStore.generateRoutes();
        dynamicRoutes.forEach((route: RouteRecordRaw) => {
          router.addRoute(route);
        });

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
      await useUserStore().resetAllState();
      NProgress.done();
      return "/login";
    }
  });

  router.afterEach(() => {
    NProgress.done();
  });
}
