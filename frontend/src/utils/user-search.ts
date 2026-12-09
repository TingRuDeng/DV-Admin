/** 用户下拉选项的本地检索。 */

export interface UserSearchFields {
  label?: string;
  username?: string;
  namePinyin?: string;
  namePinyinInitials?: string;
}

const SEARCH_SEPARATOR = /[\s,，]+/;

/**
 * 按空白或中英文逗号分词，所有词在任一字段命中即保留；空查询保持原顺序。
 */
export function filterUserOptions<T extends UserSearchFields>(
  options: readonly T[],
  query: string
): T[] {
  const terms = query
    .trim()
    .split(SEARCH_SEPARATOR)
    .filter(Boolean)
    .map((term) => term.toLowerCase());
  if (terms.length === 0) {
    return [...options];
  }
  return options.filter((option) => {
    const fields = [option.label, option.username, option.namePinyin, option.namePinyinInitials]
      .filter((value): value is string => typeof value === "string" && value.length > 0)
      .map((value) => value.toLowerCase());
    return terms.every((term) => fields.some((field) => field.includes(term)));
  });
}
