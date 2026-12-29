import { Storage } from "./storage";
import { AUTH_KEYS, ROLE_ROOT } from "@/constants";
import { useUserStoreHook } from "@/store/modules/user-store";
import router from "@/router";
import { createLogger } from "@/utils/logger";

const authLogger = createLogger("auth");

// 负责本地凭证与偏好的读写
export const AuthStorage = {
  getAccessToken(): string {
    const isRememberMe = Storage.get<boolean>(AUTH_KEYS.REMEMBER_ME, true);
    return isRememberMe
      ? Storage.get(AUTH_KEYS.ACCESS_TOKEN, "")
      : Storage.sessionGet(AUTH_KEYS.ACCESS_TOKEN, "");
  },

  getRefreshToken(): string {
    const isRememberMe = Storage.get<boolean>(AUTH_KEYS.REMEMBER_ME, true);
    return isRememberMe
      ? Storage.get(AUTH_KEYS.REFRESH_TOKEN, "")
      : Storage.sessionGet(AUTH_KEYS.REFRESH_TOKEN, "");
  },

  setTokens(accessToken: string, refreshToken: string, rememberMe: boolean): void {
    Storage.set(AUTH_KEYS.REMEMBER_ME, rememberMe);
    if (rememberMe) {
      Storage.set(AUTH_KEYS.ACCESS_TOKEN, accessToken);
      Storage.set(AUTH_KEYS.REFRESH_TOKEN, refreshToken);
      Storage.sessionRemove(AUTH_KEYS.ACCESS_TOKEN);
      Storage.sessionRemove(AUTH_KEYS.REFRESH_TOKEN);
    } else {
      Storage.sessionSet(AUTH_KEYS.ACCESS_TOKEN, accessToken);
      Storage.sessionSet(AUTH_KEYS.REFRESH_TOKEN, refreshToken);
      Storage.remove(AUTH_KEYS.ACCESS_TOKEN);
      Storage.remove(AUTH_KEYS.REFRESH_TOKEN);
    }
  },

  clearAuth(): void {
    Storage.remove(AUTH_KEYS.ACCESS_TOKEN);
    Storage.remove(AUTH_KEYS.REFRESH_TOKEN);
    Storage.sessionRemove(AUTH_KEYS.ACCESS_TOKEN);
    Storage.sessionRemove(AUTH_KEYS.REFRESH_TOKEN);
  },

  getRememberMe(): boolean {
    return Storage.get<boolean>(AUTH_KEYS.REMEMBER_ME, true);
  },
};

/**
 * 权限判断
 */
export function hasPerm(value: string | string[], type: "button" | "role" = "button"): boolean {
  const { roles, perms } = useUserStoreHook().userInfo;
  const safeRoles = Array.isArray(roles) ? roles : [];
  const safePerms = Array.isArray(perms) ? perms : [];

  // 超级管理员拥有所有权限
  if (type === "button" && safeRoles.includes(ROLE_ROOT)) {
    return true;
  }

  const auths = type === "button" ? safePerms : safeRoles;
  return typeof value === "string"
    ? auths.includes(value)
    : value.some((perm) => auths.includes(perm));
}

// 并发请求同时失效时共用同一次跳转，避免重复弹提示与重复 router.push。
let redirectingPromise: Promise<void> | null = null;

/**
 * 解析登录后要回到的目标地址：已在登录页时复用既有 redirect，避免路径套娃编码。
 */
function resolveRedirectTarget(): string {
  const currentRoute = router.currentRoute.value;
  if (currentRoute.path === "/login") {
    const existingRedirect = currentRoute.query.redirect;
    const redirectValue = Array.isArray(existingRedirect) ? existingRedirect[0] : existingRedirect;
    if (typeof redirectValue === "string" && redirectValue.length > 0) {
      return redirectValue;
    }
    return "/";
  }
  return currentRoute.fullPath;
}

async function performRedirectToLogin(message: string): Promise<void> {
  // 先记录目标地址再重置状态，避免重置路由后丢失原页面。
  const redirectTarget = resolveRedirectTarget();
  try {
    // 先显示提示，确保用户能看到
    ElNotification({
      title: "登录状态已失效",
      message: `${message}，即将跳转到登录页面...`,
      type: "error",
      duration: 5000,
      showClose: true,
      position: "top-right",
    });

    // 立即清除已失效凭证，避免延迟窗口内重新登录的新会话被稍后清理。
    await useUserStoreHook().resetAllState();

    // 延迟跳转，让用户有时间看到提示
    await new Promise((resolve) => setTimeout(resolve, 1500));

    // 延迟期间已重新登录则放弃跳转，保护新登录态。
    if (AuthStorage.getAccessToken()) {
      return;
    }

    await router.push(`/login?redirect=${encodeURIComponent(redirectTarget)}`);
  } catch (error) {
    authLogger.error("重定向到登录页失败:", error);
  }
}

/**
 * 重定向到登录页面；同一时刻只执行一次，settle 后释放以便后续再次触发。
 */
export function redirectToLogin(message: string = "请重新登录"): Promise<void> {
  if (redirectingPromise) {
    return redirectingPromise;
  }

  const promise = performRedirectToLogin(message).finally(() => {
    if (redirectingPromise === promise) {
      redirectingPromise = null;
    }
  });
  redirectingPromise = promise;
  return promise;
}
