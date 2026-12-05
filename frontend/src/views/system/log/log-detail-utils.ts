/** 将日志载荷格式化为便于排查的安全纯文本。 */
export function formatLogPayload(value: unknown): string {
  if (value === null || value === undefined) return "-";

  if (typeof value === "string") {
    const normalized = value.trim();
    if (!normalized) return "-";

    try {
      return JSON.stringify(JSON.parse(normalized), null, 2);
    } catch {
      return normalized;
    }
  }

  try {
    return JSON.stringify(value, null, 2) ?? "-";
  } catch {
    return String(value);
  }
}

const ISO_DATE_TIME_PATTERN =
  /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?$/;

function pad(value: number): string {
  return String(value).padStart(2, "0");
}

/** 将 ISO 时间显示为本地 `YYYY-MM-DD HH:mm:ss`，其他文本保持原样。 */
export function formatLogTimestamp(value?: string | null): string {
  const normalized = value?.trim();
  if (!normalized) return "—";
  if (!ISO_DATE_TIME_PATTERN.test(normalized)) return normalized;

  const date = new Date(normalized);
  if (Number.isNaN(date.getTime())) return normalized;

  return [
    `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`,
    `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`,
  ].join(" ");
}

/** 优先展示操作描述，缺省时回退为“方法 + 路径”。 */
export function formatLogOperation(log: {
  operation?: string | null;
  method?: string | null;
  path?: string | null;
}): string {
  const operation = log.operation?.trim();
  if (operation) return operation;

  const fallback = [log.method, log.path]
    .map((part) => part?.trim())
    .filter((part): part is string => Boolean(part))
    .join(" ");

  return fallback || "—";
}
