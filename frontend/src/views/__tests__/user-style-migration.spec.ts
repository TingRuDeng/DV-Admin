import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

function extractRuleBlock(source: string, selector: string) {
  const escapedSelector = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = source.match(new RegExp(`${escapedSelector}\\s*\\{([^}]*)\\}`));
  return match?.[1] ?? "";
}

describe("system user style migration", () => {
  it("uses the shared page shells and no longer depends on glass-panel or minimal-* hooks", () => {
    const source = readFileSync(resolve(process.cwd(), "src/views/system/user/index.vue"), "utf8");

    expect(source).toContain("<PageShell");
    expect(source).toContain("<ManagementToolbar");
    expect(source).toContain("<ProTable");
    expect(source).not.toContain("<ProSearch");
    expect(source).toContain("ff-management-page");
    expect(source).toContain("ff-management-data");
    expect(source).toContain(":overflow-perms");
    expect(source).toContain("ff-management-overflow-menu__danger");
    expect(source).toContain("<UserFormDrawer");
    expect(source).toContain("<UserImport");
    expect(source).toContain("<UserStatusTag");
    expect(source).toContain(':request="requestTableData"');
    expect(source).toContain('ref="tableRef"');
    expect(source).not.toContain(':data="pageData"');
    expect(source).toContain('class="ff-side-panel');
    expect(source).not.toContain("glass-panel");
    expect(source).not.toContain("minimal-");
    expect(source).not.toContain("<el-upload");
  });

  it("keeps the user form drawer in a focused child component", () => {
    const pageSource = readFileSync(
      resolve(process.cwd(), "src/views/system/user/index.vue"),
      "utf8"
    );
    const drawerSource = readFileSync(
      resolve(process.cwd(), "src/views/system/user/components/UserFormDrawer.vue"),
      "utf8"
    );

    expect(pageSource).not.toContain("<ProFormDrawer");
    expect(drawerSource).toContain("<ProFormDrawer");
    expect(drawerSource).toContain("defineExpose");
    expect(drawerSource).toContain("openCreate");
    expect(drawerSource).toContain("openEdit");
  });

  it("keeps user status label mapping behind a dedicated display component", () => {
    const statusSource = readFileSync(
      resolve(process.cwd(), "src/views/system/user/components/UserStatusTag.vue"),
      "utf8"
    );

    expect(statusSource).toContain("UserStatusTag");
    expect(statusSource).toContain("USER_STATUS_META_MAP");
    expect(statusSource).toContain("ff-status-tag");
    expect(statusSource).toContain("ff-management-status");
  });

  it("keeps management data panels sized to content so pagination follows table rows", () => {
    const userStyles = readFileSync(
      resolve(process.cwd(), "src/styles/pages/_system-user.scss"),
      "utf8"
    );
    const managementStyles = readFileSync(
      resolve(process.cwd(), "src/styles/skins/_management.scss"),
      "utf8"
    );
    const gridRule = extractRuleBlock(userStyles, ".ff-user-page__grid");
    const userMainDataRule = extractRuleBlock(
      userStyles,
      ".ff-user-page__main > .ff-management-data"
    );
    const managementPageRule = extractRuleBlock(managementStyles, ".ff-management-page");
    const managementDataRule = extractRuleBlock(managementStyles, ".ff-management-data");
    const dataPanelRule = extractRuleBlock(managementStyles, ".ff-management-data .ff-data-panel");
    const dataPanelBodyRule = extractRuleBlock(
      managementStyles,
      ".ff-management-data .ff-data-panel__body"
    );

    expect(gridRule).toContain("align-items: start;");
    expect(userMainDataRule).toContain("flex: 0 0 auto;");
    expect(managementPageRule).toContain("min-height: 0;");
    expect(managementDataRule).toContain("flex: 0 0 auto;");
    expect(dataPanelRule).toContain("flex: 0 0 auto;");
    expect(dataPanelBodyRule).toContain("flex: 0 0 auto;");

    for (const rule of [gridRule, userMainDataRule, managementDataRule]) {
      expect(rule).not.toMatch(/flex:\s*1\b/);
    }
  });
});
