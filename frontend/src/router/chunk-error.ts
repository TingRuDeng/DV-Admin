import type { RouteLocationNormalized, Router } from "vue-router";

import {
  extractClientErrorMessage,
  extractClientErrorStack,
  reportClientError,
} from "@/utils/client-diagnostics";
import { createLogger } from "@/utils/logger";

const logger = createLogger("router-chunk");

const RECOVERY_STORAGE_PREFIX = "dvadmin:router-chunk-recovery:";
const RECOVERY_TTL_MS = 30_000;

const CHUNK_ERROR_PATTERNS = [
  /failed to fetch dynamically imported module/i,
  /error loading dynamically imported module/i,
  /importing a module script failed/i,
  /failed to load module script/i,
  /unable to preload css/i,
  /loading (?:css )?chunk [^\s]+ failed/i,
];

type ChunkRecoveryRouter = Pick<Router, "beforeEach" | "onError" | "afterEach">;

// sessionStorage 不可用时仍用内存标记兜底，避免无止境刷新。
const recoveryMemory = new Map<string, number>();
let activeCleanup: (() => void) | null = null;

function getStorageKey(targetFullPath: string): string {
  return `${RECOVERY_STORAGE_PREFIX}${targetFullPath}`;
}

function readRecoveryTimestamp(targetFullPath: string): number | null {
  const key = getStorageKey(targetFullPath);
  try {
    const stored = window.sessionStorage.getItem(key);
    if (stored !== null) {
      const timestamp = Number(stored);
      if (Number.isFinite(timestamp)) {
        return timestamp;
      }
    }
  } catch {
    // 退化到内存标记。
  }
  return recoveryMemory.get(key) ?? null;
}

function hasRecentRecovery(targetFullPath: string, now: number): boolean {
  const timestamp = readRecoveryTimestamp(targetFullPath);
  return timestamp !== null && now >= timestamp && now - timestamp < RECOVERY_TTL_MS;
}

function markRecovery(targetFullPath: string, now: number): void {
  const key = getStorageKey(targetFullPath);
  recoveryMemory.set(key, now);
  try {
    window.sessionStorage.setItem(key, String(now));
  } catch {
    // sessionStorage 不可用时内存标记仍然生效。
  }
}

function clearAllRecoveryMarks(): void {
  recoveryMemory.clear();
  try {
    const keys: string[] = [];
    for (let index = 0; index < window.sessionStorage.length; index += 1) {
      const key = window.sessionStorage.key(index);
      if (key?.startsWith(RECOVERY_STORAGE_PREFIX)) {
        keys.push(key);
      }
    }
    keys.forEach((key) => window.sessionStorage.removeItem(key));
  } catch {
    // 忽略存储不可用。
  }
}

export function resolveChunkRecoveryTarget(
  to?: Pick<RouteLocationNormalized, "fullPath"> | null
): string {
  if (to?.fullPath) {
    return to.fullPath;
  }
  const { pathname, search, hash } = window.location;
  return `${pathname}${search}${hash}` || "/";
}

export function isChunkLoadError(error: unknown, depth = 0): boolean {
  if (!error || depth > 2) {
    return false;
  }

  if (typeof error === "string") {
    return CHUNK_ERROR_PATTERNS.some((pattern) => pattern.test(error));
  }

  if (typeof error !== "object") {
    return false;
  }

  const candidate = error as { name?: unknown; message?: unknown; cause?: unknown };
  if (typeof candidate.name === "string" && candidate.name === "ChunkLoadError") {
    return true;
  }

  if (
    typeof candidate.message === "string" &&
    CHUNK_ERROR_PATTERNS.some((pattern) => pattern.test(candidate.message as string))
  ) {
    return true;
  }

  return candidate.cause !== undefined && isChunkLoadError(candidate.cause, depth + 1);
}

function recoverFromChunkError(error: unknown, targetFullPath: string): void {
  if (!isChunkLoadError(error)) {
    return;
  }

  const target = targetFullPath || "/";
  const now = Date.now();
  if (hasRecentRecovery(target, now)) {
    logger.error("动态分片加载失败且已重试，停止循环刷新:", target, error);
    reportClientError({
      kind: "chunk_error",
      message: extractClientErrorMessage(error) || "Chunk load failed",
      stack: extractClientErrorStack(error),
      path: target,
      info: "recovery_limit",
    });
    return;
  }

  markRecovery(target, now);
  logger.warn("动态分片加载失败，刷新入口并直达目标路由:", target, error);
  reportClientError({
    kind: "chunk_error",
    message: extractClientErrorMessage(error) || "Chunk load failed",
    stack: extractClientErrorStack(error),
    path: target,
    info: "recovery_reload",
  });
  window.location.assign(target);
}

function getVitePreloadError(event: Event): unknown {
  const preloadEvent = event as Event & { payload?: unknown; detail?: unknown };
  if (preloadEvent.payload !== undefined) {
    return preloadEvent.payload;
  }
  if (preloadEvent.detail !== undefined) {
    return preloadEvent.detail;
  }
  // vite:preloadError 事件本身即表示动态模块预加载失败。
  return "Failed to fetch dynamically imported module";
}

/**
 * 注册动态分片加载失败恢复；重复调用返回既有清理函数，避免重复绑定监听器。
 */
export function setupChunkErrorRecovery(router: ChunkRecoveryRouter): () => void {
  if (activeCleanup) {
    return activeCleanup;
  }

  let pendingNavigationFullPath: string | null = null;

  const removeBeforeEachListener = router.beforeEach((to) => {
    pendingNavigationFullPath = to.fullPath;
  });

  const removeErrorListener = router.onError((error, to) => {
    const target = to?.fullPath || pendingNavigationFullPath || resolveChunkRecoveryTarget();
    pendingNavigationFullPath = null;
    recoverFromChunkError(error, target);
  });

  const removeAfterEachListener = router.afterEach(() => {
    pendingNavigationFullPath = null;
  });

  const handleVitePreloadError = (event: Event) => {
    event.preventDefault();
    const target = pendingNavigationFullPath || resolveChunkRecoveryTarget();
    pendingNavigationFullPath = null;
    recoverFromChunkError(getVitePreloadError(event), target);
  };
  window.addEventListener("vite:preloadError", handleVitePreloadError);

  const cleanup = () => {
    if (typeof removeBeforeEachListener === "function") {
      removeBeforeEachListener();
    }
    if (typeof removeErrorListener === "function") {
      removeErrorListener();
    }
    if (typeof removeAfterEachListener === "function") {
      removeAfterEachListener();
    }
    window.removeEventListener("vite:preloadError", handleVitePreloadError);
    pendingNavigationFullPath = null;
    clearAllRecoveryMarks();
    if (activeCleanup === cleanup) {
      activeCleanup = null;
    }
  };
  activeCleanup = cleanup;
  return cleanup;
}
