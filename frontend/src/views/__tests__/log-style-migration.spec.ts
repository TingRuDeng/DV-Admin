import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

describe("system log style migration", () => {
  it("uses PageShell, ManagementToolbar and request-driven ProTable without legacy containers", () => {
    const source = readFileSync(resolve(process.cwd(), "src/views/system/log/index.vue"), "utf8");

    expect(source).toContain("<PageShell");
    expect(source).toContain("ff-management-page");
    expect(source).toContain("<ManagementToolbar");
    expect(source).toContain("ff-management-data");
    expect(source).toContain("<ProTable");
    expect(source).toContain(':request="requestTableData"');
    expect(source).toContain('ref="tableRef"');
    expect(source).toContain("LogDetailDialog");
    expect(source).toContain('prop="status"');
    expect(source).toContain("openDetailDialog");
    expect(source).not.toContain("<ProSearch");
    expect(source).not.toContain("<FilterPanel");
    expect(source).not.toContain("<DataPanel");
    expect(source).not.toContain("minimal-");
    expect(source).not.toContain("glass-panel");
  });
});
