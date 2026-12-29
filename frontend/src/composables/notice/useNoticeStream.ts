import { AuthStorage } from "@/utils/auth";
import { useUserStoreHook } from "@/store/modules/user-store";

export interface NoticeStreamPublishedPayload {
  id: string;
  title?: string;
  type?: number;
  publishTime?: string;
}

export interface NoticeStreamRevokedPayload {
  id: string;
}

export interface NoticeStreamOptions {
  onPublished?: (payload: NoticeStreamPublishedPayload) => void;
  onRevoked?: (payload: NoticeStreamRevokedPayload) => void;
  onReconnect?: () => void | Promise<void>;
  onRetryExhausted?: () => void | Promise<void>;
  reconnectBaseDelayMs?: number;
  maxReconnectAttempts?: number;
}

export interface NoticeStreamController {
  start: () => void;
  stop: () => void;
  disconnect: () => void;
}

function buildNoticeStreamUrl(): string {
  const baseAPI = String(import.meta.env.VITE_APP_BASE_API || "").replace(/\/+$/, "");
  const apiVersion = String(import.meta.env.VITE_APP_API_VERSION || "")
    .trim()
    .replace(/^\/+|\/+$/g, "");
  const streamPath = apiVersion
    ? `/api/${apiVersion}/system/notices/stream`
    : "/api/system/notices/stream";
  return `${baseAPI}${streamPath}`;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function normalizeID(value: unknown): string | null {
  if (typeof value === "number" && Number.isFinite(value)) {
    return String(value);
  }
  if (typeof value === "string" && value.trim() !== "") {
    return value;
  }
  return null;
}

function parsePublishedPayload(raw: string): NoticeStreamPublishedPayload | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!isRecord(parsed)) return null;
  const id = normalizeID(parsed.id);
  if (!id) return null;
  const payload: NoticeStreamPublishedPayload = { id };
  if (typeof parsed.title === "string") payload.title = parsed.title;
  if (typeof parsed.type === "number") payload.type = parsed.type;
  if (typeof parsed.publishTime === "string") payload.publishTime = parsed.publishTime;
  return payload;
}

function parseRevokedPayload(raw: string): NoticeStreamRevokedPayload | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!isRecord(parsed)) return null;
  const id = normalizeID(parsed.id);
  if (!id) return null;
  return { id };
}

function parseStreamClosedReason(raw: string): string | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!isRecord(parsed) || typeof parsed.reason !== "string") return null;
  return parsed.reason;
}

function createSseParser(onEvent: (eventName: string, data: string) => void) {
  let buffer = "";
  let eventName = "";
  let dataLines: string[] = [];

  function dispatch() {
    const data = dataLines.join("\n");
    const hasEvent = eventName !== "" || dataLines.length > 0;
    const name = eventName || "message";
    eventName = "";
    dataLines = [];
    if (!hasEvent) return;
    onEvent(name, data);
  }

  function processLine(line: string) {
    if (line === "") {
      dispatch();
      return;
    }
    if (line.startsWith(":")) return;
    const colonIndex = line.indexOf(":");
    const field = colonIndex === -1 ? line : line.slice(0, colonIndex);
    let value = colonIndex === -1 ? "" : line.slice(colonIndex + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    if (field === "event") {
      eventName = value;
    } else if (field === "data") {
      dataLines.push(value);
    }
  }

  function feed(chunk: string) {
    buffer += chunk;
    while (true) {
      let lineEnd = -1;
      let separatorLength = 0;
      for (let index = 0; index < buffer.length; index += 1) {
        const character = buffer[index];
        if (character === "\r") {
          if (index === buffer.length - 1) break;
          if (buffer[index + 1] === "\n") {
            lineEnd = index;
            separatorLength = 2;
          } else {
            lineEnd = index;
            separatorLength = 1;
          }
          break;
        }
        if (character === "\n") {
          lineEnd = index;
          separatorLength = 1;
          break;
        }
      }
      if (lineEnd === -1) break;
      const line = buffer.slice(0, lineEnd);
      buffer = buffer.slice(lineEnd + separatorLength);
      processLine(line);
    }
    if (buffer === "\r") {
      buffer = "";
      processLine("");
    }
  }

  return { feed };
}

function invokeCallback(callback: (() => void | Promise<void>) | undefined) {
  if (!callback) return;
  try {
    const result = callback();
    if (result && typeof result.then === "function") {
      void result.catch(() => undefined);
    }
  } catch {
    // 回调由调用方处理快照状态，流生命周期不因快照刷新失败中止。
  }
}

export function useNoticeStream(options: NoticeStreamOptions = {}): NoticeStreamController {
  const baseDelay = options.reconnectBaseDelayMs ?? 1000;
  const maxRetries = options.maxReconnectAttempts ?? 3;
  let stopped = false;
  let unavailable = false;
  let started = false;
  // 记录最近一次触发鉴权失效的令牌，避免服务端持续拒绝同一令牌时死循环重建连接
  let lastAuthFailedToken: string | null = null;
  let reconnectAttempts = 0;
  let activeController: AbortController | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;

  function clearRetryTimer() {
    if (retryTimer !== null) {
      clearTimeout(retryTimer);
      retryTimer = null;
    }
  }

  function terminate() {
    stopped = true;
    clearRetryTimer();
    const controller = activeController;
    activeController = null;
    controller?.abort();
  }

  function cancelResponseBody(response: Response) {
    if (response.body) {
      void response.body.cancel().catch(() => undefined);
    }
  }

  async function refreshTokenAndReconnect(connectionToken: string) {
    try {
      await useUserStoreHook().refreshToken();
    } catch {
      terminate();
      return;
    }
    if (stopped || unavailable) return;
    const refreshedToken = AuthStorage.getAccessToken();
    if (!refreshedToken || refreshedToken === connectionToken) {
      terminate();
      return;
    }
    reconnectAttempts = 0;
    clearRetryTimer();
    // 重建成功后触发 onReconnect，补拉断流期间可能错过的通知快照
    void connect(true);
  }

  function handleAuthInvalid(connectionToken: string) {
    if (stopped || unavailable) return;
    const currentToken = AuthStorage.getAccessToken();
    if (currentToken && currentToken !== connectionToken) {
      if (connectionToken === lastAuthFailedToken) {
        terminate();
        return;
      }
      lastAuthFailedToken = connectionToken;
      reconnectAttempts = 0;
      clearRetryTimer();
      void connect(true);
      return;
    }
    if (
      connectionToken !== lastAuthFailedToken &&
      AuthStorage.getRefreshToken() &&
      (!currentToken || currentToken === connectionToken)
    ) {
      lastAuthFailedToken = connectionToken;
      void refreshTokenAndReconnect(connectionToken);
      return;
    }
    terminate();
  }

  function scheduleRetry() {
    if (stopped || unavailable) return;
    if (reconnectAttempts >= maxRetries) {
      terminate();
      invokeCallback(options.onRetryExhausted);
      return;
    }
    const delay = baseDelay * 2 ** reconnectAttempts;
    reconnectAttempts += 1;
    clearRetryTimer();
    retryTimer = setTimeout(() => {
      retryTimer = null;
      void connect(true);
    }, delay);
  }

  async function connect(isReconnectAttempt: boolean): Promise<void> {
    if (stopped || unavailable) return;
    const tokenAtConnect = AuthStorage.getAccessToken();
    const controller = new AbortController();
    activeController = controller;
    let authInvalidFromEvent = false;
    try {
      const response = await fetch(buildNoticeStreamUrl(), {
        method: "GET",
        headers: {
          Authorization: `Bearer ${tokenAtConnect}`,
          Accept: "text/event-stream",
        },
        cache: "no-store",
        signal: controller.signal,
      });
      if (stopped) {
        controller.abort();
        return;
      }
      if (
        response.status === 404 ||
        response.status === 405 ||
        response.status === 406 ||
        response.status === 501
      ) {
        cancelResponseBody(response);
        unavailable = true;
        terminate();
        return;
      }
      if (response.status === 401) {
        cancelResponseBody(response);
        handleAuthInvalid(tokenAtConnect);
        return;
      }
      if (response.status === 429) {
        cancelResponseBody(response);
        scheduleRetry();
        return;
      }
      if (!response.ok || !response.body) {
        cancelResponseBody(response);
        scheduleRetry();
        return;
      }

      // 连接成功说明当前令牌已恢复可用，允许后续再次发生令牌失效时重建
      lastAuthFailedToken = null;
      reconnectAttempts = 0;
      if (isReconnectAttempt) {
        invokeCallback(options.onReconnect);
      }
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      const parser = createSseParser((eventName, data) => {
        if (eventName === "notice.published") {
          const payload = parsePublishedPayload(data);
          if (payload) options.onPublished?.(payload);
          return;
        }
        if (eventName === "notice.revoked") {
          const payload = parseRevokedPayload(data);
          if (payload) options.onRevoked?.(payload);
          return;
        }
        if (eventName === "stream.closed" && parseStreamClosedReason(data) === "auth_invalid") {
          authInvalidFromEvent = true;
        }
      });

      while (!stopped) {
        const { done, value } = await reader.read();
        if (done) {
          const tail = decoder.decode();
          if (tail) parser.feed(tail);
          break;
        }
        if (value && value.length > 0) {
          parser.feed(decoder.decode(value, { stream: true }));
        }
        if (authInvalidFromEvent) {
          controller.abort();
          break;
        }
      }
      if (stopped) return;
      if (authInvalidFromEvent) {
        handleAuthInvalid(tokenAtConnect);
        return;
      }
      scheduleRetry();
    } catch {
      if (stopped) return;
      if (authInvalidFromEvent) {
        handleAuthInvalid(tokenAtConnect);
        return;
      }
      if (controller.signal.aborted) return;
      scheduleRetry();
    } finally {
      if (activeController === controller) {
        activeController = null;
      }
    }
  }

  function start() {
    if (stopped || started) return;
    started = true;
    void connect(false);
  }

  return {
    start,
    stop: terminate,
    disconnect: terminate,
  };
}
