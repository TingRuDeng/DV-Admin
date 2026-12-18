/**
 * 判断筛选模型里是否存在有效条件。
 *
 * undefined、null、纯空白字符串与空数组视为无筛选值；数字（含 0）、
 * 布尔值（含 false）都是合法筛选值，嵌套对象递归判定。
 */
export function hasActiveFilterValues(
  model: Record<string, unknown> | null | undefined,
  ignoreKeys: readonly string[] = []
): boolean {
  if (!model || typeof model !== "object") {
    return false;
  }
  const ignored = new Set(ignoreKeys);
  return Object.entries(model).some(([key, value]) => {
    if (ignored.has(key)) {
      return false;
    }
    return isActiveFilterValue(value);
  });
}

function isActiveFilterValue(value: unknown): boolean {
  if (value === undefined || value === null) {
    return false;
  }
  if (typeof value === "string") {
    return value.trim() !== "";
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return true;
  }
  if (Array.isArray(value)) {
    return value.some(isActiveFilterValue);
  }
  if (value instanceof Date) {
    return !Number.isNaN(value.getTime());
  }
  if (typeof value === "object") {
    return Object.values(value as Record<string, unknown>).some(isActiveFilterValue);
  }
  return false;
}
