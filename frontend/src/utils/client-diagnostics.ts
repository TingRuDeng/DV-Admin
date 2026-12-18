import type { App, ComponentPublicInstance } from "vue";
import type { RouteLocationNormalized, Router } from "vue-router";

import { AuthStorage } from "@/utils/auth";
import { createLogger } from "@/utils/logger";

const diagnosticsLogger = createLogger("client-diagnostics");

export const CLIENT_DIAGNOSTIC_STORAGE_KEY = "dvadmin:client-diag";
export const MAX_CLIENT_DIAGNOSTIC_EVENTS = 50;
export const MAX_RECENT_ROUTES = 5;
export const MAX_MESSAGE_LENGTH = 500;
export const MAX_PATH_LENGTH = 256;
export const MAX_STACK_LENGTH = 2000;
export const MAX_COMPONENT_LENGTH = 120;
export const MAX_INFO_LENGTH = 120;

export const CLIENT_ERROR_KINDS = [
  "vue_error",
  "window_error",
  "unhandled_rejection",
  "chunk_error",
  "guard_error",
  "app_render_error",
] as const;

export type ClientErrorKind = (typeof CLIENT_ERROR_KINDS)[number];
export type ClientDiagnosticKind = ClientErrorKind | "route";

export interface ClientDiagnosticEvent {
  ts: number;
  kind: ClientDiagnosticKind;
  path: string;
  message: string;
  detail?: string;
}

export interface ClientErrorReportPayload {
  kind: ClientErrorKind;
  message: string;
  path?: string;
  stack?: string;
  component?: string;
  info?: string;
}

interface ClientDiagnosticsDebugApi {
  dump: () => ClientDiagnosticEvent[];
  clear: () => void;
}

declare global {
  interface Window {
    __dvadminDiag: ClientDiagnosticsDebugApi;
  }
}

const DEDUPE_WINDOW_MS = 30_000;
const RATE_LIMIT_WINDOW_MS = 60_000;
const RATE_LIMIT_MAX_REPORTS = 10;
const REDACTION_MASK = "******";
const SENSITIVE_HEADER_PATTERN =
  /(\b(?:(?:Proxy-)?Authorization|Set-Cookie|Cookie)\s*[:=]\s*)[^\r\n]+/gi;
const URL_QUERY_SENSITIVE_PATTERN =
  /([?&](?:code|state|ticket|access[_-]?token|refresh[_-]?token|password|passwd|secret|sessionid|csrf[_-]?token|api[_-]?key|apikey|token)=)[^&#\s"',;<>\]{}]+/gi;
const SENSITIVE_PAIR_PATTERN =
  /(^|[^A-Za-z0-9_])(["']?(?:access[_-]?token|refresh[_-]?token|api[_-]?key|csrf[_-]?token|authorization|set-cookie|cookie|password|passwd|secret|sessionid|token|ticket|apikey)["']?\s*[:=]\s*["']?)[^&\s"',;<>\]{}]+/gi;
const BEARER_PATTERN = /(\bBearer\s+)[A-Za-z0-9._~+/=-]+/gi;
const JWT_PATTERN = /\beyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*/g;

let memoryEvents: ClientDiagnosticEvent[] = [];
let storageWriteFailed = false;
const lastReportAt = new Map<string, number>();
let recentReportTimes: number[] = [];
let activeCleanup: (() => void) | null = null;

function truncateText(value: unknown, maxLength: number): string {
  if (value === null || value === undefined) {
    return "";
  }
  const text = typeof value === "string" ? value : String(value);
  return text.length > maxLength ? text.slice(0, maxLength) : text;
}

function maskMatchedValue(match: string, prefix: string): string {
  return prefix ? `${prefix}${REDACTION_MASK}` : match;
}

function maskBoundaryAndPrefix(match: string, boundary: string, prefix: string): string {
  return prefix ? `${boundary}${prefix}${REDACTION_MASK}` : match;
}

export function redactDiagnosticText(value: unknown): string {
  const text = typeof value === "string" ? value : String(value ?? "");
  return text
    .replace(SENSITIVE_HEADER_PATTERN, maskMatchedValue)
    .replace(URL_QUERY_SENSITIVE_PATTERN, maskMatchedValue)
    .replace(BEARER_PATTERN, maskMatchedValue)
    .replace(SENSITIVE_PAIR_PATTERN, maskBoundaryAndPrefix)
    .replace(JWT_PATTERN, REDACTION_MASK);
}

function sanitizeDiagnosticText(value: unknown, maxLength: number): string {
  return truncateText(redactDiagnosticText(value), maxLength);
}

function isClientErrorKind(kind: unknown): kind is ClientErrorKind {
  return typeof kind === "string" && (CLIENT_ERROR_KINDS as readonly string[]).includes(kind);
}

function stripControlChars(input: string): string {
  let result = "";
  for (const char of input) {
    const code = char.charCodeAt(0);
    if (code >= 0x20 && code !== 0x7f) {
      result += char;
    }
  }
  return result;
}

export function sanitizeDiagnosticPath(input: unknown): string {
  const raw = typeof input === "string" ? input.trim() : "";
  if (!raw) {
    return "/";
  }
  const withoutQuery = raw.split(/[?#]/, 1)[0] || "/";
  let pathname = withoutQuery;
  if (/^[a-z][a-z\d+.-]*:\/\//i.test(withoutQuery)) {
    try {
      pathname = new URL(withoutQuery).pathname || "/";
    } catch {
      pathname = withoutQuery;
    }
  }
  const cleaned = stripControlChars(pathname).trim() || "/";
  return truncateText(cleaned, MAX_PATH_LENGTH);
}

export function extractClientErrorMessage(error: unknown): string {
  if (typeof error === "string") {
    return error;
  }
  if (error instanceof Error) {
    return error.message || error.name || "Unknown error";
  }
  if (error && typeof error === "object") {
    const candidate = error as { message?: unknown; reason?: unknown; name?: unknown };
    if (typeof candidate.message === "string" && candidate.message) {
      return candidate.message;
    }
    if (typeof candidate.reason === "string" && candidate.reason) {
      return candidate.reason;
    }
    if (typeof candidate.name === "string" && candidate.name) {
      return candidate.name;
    }
    // 任意业务对象或 Axios 配置不序列化，避免把请求体/凭据带入诊断日志。
    return "Non-Error rejection";
  }
  return error === null || error === undefined ? "" : String(error);
}

export function extractClientErrorStack(error: unknown): string {
  if (error && typeof error === "object") {
    const stack = (error as { stack?: unknown }).stack;
    if (typeof stack === "string") {
      return stack;
    }
  }
  return "";
}

function currentPath(): string {
  if (typeof window === "undefined") {
    return "/";
  }
  return sanitizeDiagnosticPath(window.location?.pathname || "/");
}

function isValidStoredEvent(value: unknown): value is ClientDiagnosticEvent {
  if (!value || typeof value !== "object") {
    return false;
  }
  const candidate = value as Partial<ClientDiagnosticEvent>;
  return (
    typeof candidate.ts === "number" &&
    typeof candidate.kind === "string" &&
    typeof candidate.path === "string" &&
    typeof candidate.message === "string"
  );
}

function readStoredEvents(): ClientDiagnosticEvent[] {
  if (storageWriteFailed) {
    return memoryEvents;
  }
  if (typeof window === "undefined") {
    return memoryEvents;
  }
  try {
    const raw = window.sessionStorage.getItem(CLIENT_DIAGNOSTIC_STORAGE_KEY);
    if (!raw) {
      return memoryEvents;
    }
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return memoryEvents;
    }
    memoryEvents = parsed.filter(isValidStoredEvent).slice(-MAX_CLIENT_DIAGNOSTIC_EVENTS);
    return memoryEvents;
  } catch {
    // sessionStorage 不可用时继续使用内存数组。
    return memoryEvents;
  }
}

function writeStoredEvents(events: ClientDiagnosticEvent[]): void {
  memoryEvents = events.slice(-MAX_CLIENT_DIAGNOSTIC_EVENTS);
  if (typeof window === "undefined" || storageWriteFailed) {
    return;
  }
  try {
    window.sessionStorage.setItem(CLIENT_DIAGNOSTIC_STORAGE_KEY, JSON.stringify(memoryEvents));
  } catch {
    // 隐私模式或配额失败时保留内存缓冲。
    storageWriteFailed = true;
  }
}

function appendDiagnosticEvent(event: ClientDiagnosticEvent): void {
  const events = readStoredEvents();
  const normalized: ClientDiagnosticEvent = {
    ts: Number.isFinite(event.ts) ? event.ts : Date.now(),
    kind: event.kind,
    path: sanitizeDiagnosticPath(event.path),
    message: sanitizeDiagnosticText(event.message, MAX_MESSAGE_LENGTH),
  };
  const detail = sanitizeDiagnosticText(event.detail, MAX_STACK_LENGTH);
  if (detail) {
    normalized.detail = detail;
  }
  events.push(normalized);
  writeStoredEvents(events.slice(-MAX_CLIENT_DIAGNOSTIC_EVENTS));
}

export function getClientDiagnostics(): ClientDiagnosticEvent[] {
  return readStoredEvents().map((event) => ({ ...event }));
}

export function clearClientDiagnostics(): void {
  memoryEvents = [];
  storageWriteFailed = false;
  lastReportAt.clear();
  recentReportTimes = [];
  if (typeof window === "undefined") {
    return;
  }
  try {
    window.sessionStorage.removeItem(CLIENT_DIAGNOSTIC_STORAGE_KEY);
  } catch {
    // 忽略存储不可用。
  }
}

export function recordRouteDiagnostic(path: unknown): void {
  appendDiagnosticEvent({
    ts: Date.now(),
    kind: "route",
    path: sanitizeDiagnosticPath(path),
    message: "",
  });
}

function getRecentRoutes(): string[] {
  return readStoredEvents()
    .filter((event) => event.kind === "route")
    .slice(-MAX_RECENT_ROUTES)
    .map((event) => event.path);
}

function getAccessTokenSafely(): string {
  try {
    return AuthStorage.getAccessToken() || "";
  } catch {
    return "";
  }
}

function buildClientErrorUrl(): string {
  const baseApi = String(import.meta.env.VITE_APP_BASE_API || "").replace(/\/+$/, "");
  const apiVersion = String(import.meta.env.VITE_APP_API_VERSION || "v1").trim() || "v1";
  return `${baseApi}/api/${apiVersion}/system/client-errors/`;
}

function pruneReportState(now: number): void {
  recentReportTimes = recentReportTimes.filter(
    (timestamp) => now - timestamp < RATE_LIMIT_WINDOW_MS
  );
  if (lastReportAt.size > 100) {
    for (const [key, timestamp] of lastReportAt) {
      if (now - timestamp >= DEDUPE_WINDOW_MS) {
        lastReportAt.delete(key);
      }
    }
  }
}

function sendClientErrorReport(
  payload: ClientErrorReportPayload & {
    path: string;
    stack: string;
    component: string;
    info: string;
  },
  token: string
): void {
  try {
    const message = sanitizeDiagnosticText(payload.message, MAX_MESSAGE_LENGTH);
    const stack = sanitizeDiagnosticText(payload.stack, MAX_STACK_LENGTH);
    const component = sanitizeDiagnosticText(payload.component, MAX_COMPONENT_LENGTH);
    const info = sanitizeDiagnosticText(payload.info, MAX_INFO_LENGTH);
    const body: Record<string, unknown> = {
      kind: payload.kind,
      message,
      path: payload.path,
      recentRoutes: getRecentRoutes(),
    };
    if (stack) {
      body.stack = stack;
    }
    if (component) {
      body.component = component;
    }
    if (info) {
      body.info = info;
    }
    const result = fetch(buildClientErrorUrl(), {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(body),
      keepalive: true,
    });
    if (result && typeof result.catch === "function") {
      void result.catch(() => undefined);
    }
  } catch {
    // 上报失败静默吞掉，绝不走 Axios 全局错误链或递归上报。
  }
}

export function reportClientError(input: ClientErrorReportPayload): void {
  try {
    if (!input || !isClientErrorKind(input.kind)) {
      return;
    }
    const now = Date.now();
    const path = sanitizeDiagnosticPath(input.path ?? currentPath());
    const message =
      sanitizeDiagnosticText(input.message, MAX_MESSAGE_LENGTH) || "Unknown client error";
    const stack = sanitizeDiagnosticText(input.stack, MAX_STACK_LENGTH);
    const component = sanitizeDiagnosticText(input.component, MAX_COMPONENT_LENGTH);
    const info = sanitizeDiagnosticText(input.info, MAX_INFO_LENGTH);
    appendDiagnosticEvent({
      ts: now,
      kind: input.kind,
      path,
      message,
      detail: stack || info || component,
    });

    const token = getAccessTokenSafely();
    if (!token) {
      return;
    }
    pruneReportState(now);
    const dedupeKey = `${input.kind}|${path}|${message}`;
    const lastReportedAt = lastReportAt.get(dedupeKey);
    if (lastReportedAt !== undefined && now - lastReportedAt < DEDUPE_WINDOW_MS) {
      return;
    }
    if (recentReportTimes.length >= RATE_LIMIT_MAX_REPORTS) {
      return;
    }
    lastReportAt.set(dedupeKey, now);
    recentReportTimes.push(now);
    sendClientErrorReport(
      {
        kind: input.kind,
        message,
        path,
        stack,
        component,
        info,
      },
      token
    );
  } catch {
    // 诊断链路自身失败不得影响业务主流程。
  }
}

function resolveComponentName(instance: ComponentPublicInstance | null): string {
  if (!instance || typeof instance !== "object") {
    return "";
  }
  const candidate = instance as unknown as {
    $options?: { name?: unknown; __name?: unknown };
    $?: { type?: { name?: unknown; __name?: unknown } };
  };
  const names = [
    candidate.$options?.name,
    candidate.$options?.__name,
    candidate.$?.type?.name,
    candidate.$?.type?.__name,
  ];
  const name = names.find((item) => typeof item === "string" && item.trim());
  return typeof name === "string" ? truncateText(name, MAX_COMPONENT_LENGTH) : "";
}

function installDebugApi(): void {
  if (typeof window === "undefined") {
    return;
  }
  window.__dvadminDiag = {
    dump: () => getClientDiagnostics(),
    clear: () => {
      clearClientDiagnostics();
    },
  };
}

installDebugApi();

type DiagnosticsRouter = Pick<Router, "afterEach">;

export function setupClientDiagnostics(app: App, router: DiagnosticsRouter): () => void {
  if (activeCleanup) {
    return activeCleanup;
  }
  installDebugApi();

  const previousErrorHandler = app.config.errorHandler;
  const handleVueError = (
    error: unknown,
    instance: ComponentPublicInstance | null,
    info: string
  ) => {
    const message = extractClientErrorMessage(error) || "Vue error";
    reportClientError({
      kind: "vue_error",
      message,
      stack: extractClientErrorStack(error),
      component: resolveComponentName(instance),
      info: truncateText(info, MAX_INFO_LENGTH),
      path: currentPath(),
    });
    if (typeof previousErrorHandler === "function") {
      previousErrorHandler(error, instance, info);
    }
    diagnosticsLogger.error(`[Vue error] ${message}`, error, info);
  };
  app.config.errorHandler = handleVueError;

  const handleWindowError = (event: Event) => {
    const errorEvent = event as ErrorEvent;
    const error = errorEvent.error;
    const message = typeof errorEvent.message === "string" ? errorEvent.message : "";
    // 图片/脚本等资源加载错误没有 error 对象与 message，不记录为脚本异常。
    if (!error && !message) {
      return;
    }
    reportClientError({
      kind: "window_error",
      message: message || extractClientErrorMessage(error) || "Window error",
      stack: extractClientErrorStack(error),
      path: currentPath(),
    });
  };

  const handleUnhandledRejection = (event: Event) => {
    const reason = (event as PromiseRejectionEvent).reason;
    reportClientError({
      kind: "unhandled_rejection",
      message: extractClientErrorMessage(reason) || "Unhandled promise rejection",
      stack: extractClientErrorStack(reason),
      path: currentPath(),
    });
  };

  window.addEventListener("error", handleWindowError);
  window.addEventListener("unhandledrejection", handleUnhandledRejection);
  const removeAfterEach = router.afterEach((to: RouteLocationNormalized) => {
    recordRouteDiagnostic(to?.fullPath || to?.path || currentPath());
  });

  const cleanup = () => {
    window.removeEventListener("error", handleWindowError);
    window.removeEventListener("unhandledrejection", handleUnhandledRejection);
    if (typeof removeAfterEach === "function") {
      removeAfterEach();
    }
    if (app.config.errorHandler === handleVueError) {
      app.config.errorHandler = previousErrorHandler;
    }
    lastReportAt.clear();
    recentReportTimes = [];
    if (activeCleanup === cleanup) {
      activeCleanup = null;
    }
  };
  activeCleanup = cleanup;
  return cleanup;
}
