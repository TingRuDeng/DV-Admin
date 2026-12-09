import { describe, expect, it } from "vitest";
import { filterUserOptions } from "../user-search";

const OPTIONS = [
  {
    id: 1,
    label: "张三",
    username: "employee017",
    namePinyin: "zhangsan zhangsan",
    namePinyinInitials: "zs",
  },
  {
    id: 2,
    label: "李四",
    username: "employee018",
    namePinyin: "lisi",
    namePinyinInitials: "ls",
  },
];

describe("filterUserOptions", () => {
  it("returns the original order for an empty query", () => {
    expect(filterUserOptions(OPTIONS, "")).toEqual(OPTIONS);
    expect(filterUserOptions(OPTIONS, "   ")).toEqual(OPTIONS);
  });

  it("matches label, username, full pinyin and initials case-insensitively", () => {
    expect(filterUserOptions(OPTIONS, "张").map((item) => item.id)).toEqual([1]);
    expect(filterUserOptions(OPTIONS, "EMPLOYEE018").map((item) => item.id)).toEqual([2]);
    expect(filterUserOptions(OPTIONS, "ZhangSan").map((item) => item.id)).toEqual([1]);
    expect(filterUserOptions(OPTIONS, "ZS").map((item) => item.id)).toEqual([1]);
  });

  it("requires every whitespace or comma separated term to match a field", () => {
    expect(filterUserOptions(OPTIONS, "employee017 zhangsan").map((item) => item.id)).toEqual([1]);
    expect(filterUserOptions(OPTIONS, "employee017，lisi")).toEqual([]);
    expect(filterUserOptions(OPTIONS, "employee017 lisi")).toEqual([]);
    expect(filterUserOptions(OPTIONS, "employee017 employee018")).toEqual([]);
  });
});
