/**
 * 判断筛选值是否已选择。
 * 数字 0 与布尔 false 是合法筛选值，只有 undefined、null 与空字符串视为未选择。
 */
export function hasFilterValue(value: unknown): boolean {
  return value !== undefined && value !== null && value !== "";
}
