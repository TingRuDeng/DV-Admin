import { describe, expect, it } from "vitest";
import { formatLogOperation, formatLogPayload, formatLogTimestamp } from "../log-detail-utils";

function expectedLocalTimestamp(value: string): string {
  const date = new Date(value);
  const pad = (part: number) => String(part).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(
    date.getHours()
  )}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

describe("formatLogPayload", () => {
  it("formats JSON payloads for inspection", () => {
    expect(formatLogPayload('{"ok":true,"count":2}')).toBe('{\n  "ok": true,\n  "count": 2\n}');
  });

  it("keeps plain text and normalizes empty values", () => {
    expect(formatLogPayload("request failed")).toBe("request failed");
    expect(formatLogPayload("   ")).toBe("-");
  });

  it("formats structured request context without requiring a JSON string", () => {
    expect(formatLogPayload({ pathParams: { userId: "7" }, truncated: false })).toBe(
      '{\n  "pathParams": {\n    "userId": "7"\n  },\n  "truncated": false\n}'
    );
  });
});

describe("formatLogTimestamp", () => {
  it("formats ISO timestamps in local time with seconds precision", () => {
    const offsetValue = "2026-12-05T07:46:07.195219+08:00";
    const utcValue = "2026-12-05T07:46:07.195Z";

    expect(formatLogTimestamp(offsetValue)).toBe(expectedLocalTimestamp(offsetValue));
    expect(formatLogTimestamp(utcValue)).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
  });

  it("keeps existing formatted text, trims plain text, and normalizes empty values", () => {
    expect(formatLogTimestamp("2026-12-05 07:46:07")).toBe("2026-12-05 07:46:07");
    expect(formatLogTimestamp("  刚刚  ")).toBe("刚刚");
    expect(formatLogTimestamp(undefined)).toBe("—");
    expect(formatLogTimestamp(null)).toBe("—");
    expect(formatLogTimestamp("   ")).toBe("—");
  });

  it("returns ISO-looking invalid text unchanged", () => {
    expect(formatLogTimestamp("2026-13-99T99:99:99Z")).toBe("2026-13-99T99:99:99Z");
  });
});

describe("formatLogOperation", () => {
  it("prefers a trimmed operation description", () => {
    expect(
      formatLogOperation({ operation: " 新增用户 ", method: "POST", path: "/api/users" })
    ).toBe("新增用户");
  });

  it("falls back to method and path when the operation is empty", () => {
    expect(formatLogOperation({ operation: "  ", method: " POST ", path: " /api/users " })).toBe(
      "POST /api/users"
    );
    expect(formatLogOperation({ operation: null, method: null, path: "/api/users" })).toBe(
      "/api/users"
    );
  });

  it("returns an em dash when every field is empty", () => {
    expect(formatLogOperation({ operation: "", method: "", path: "" })).toBe("—");
  });
});
