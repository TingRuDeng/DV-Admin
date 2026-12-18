import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const repoRoot = resolve(process.cwd(), "..");

function readRepoFile(relativePath: string) {
  return readFileSync(resolve(repoRoot, relativePath), "utf8");
}

function hasRepoFile(relativePath: string) {
  return existsSync(resolve(repoRoot, relativePath));
}

describe("system config orphan governance", () => {
  it("does not ship system config frontend code before backend route and permission contract exist", () => {
    const goOpenAPI = readRepoFile("go-backend/openapi.yaml");
    const goPermissionSeeds = readRepoFile("go-backend/internal/db/seed.go");
    const djangoRoutes = readRepoFile("backend/drf_admin/apps/system/urls.py");
    const permissionSeeds = readRepoFile("backend/init_data.json");
    const pageStyles = readRepoFile("frontend/src/styles/pages/index.scss");

    expect(goOpenAPI).not.toContain("/api/v1/system/configs");
    expect(goOpenAPI).not.toContain("system:configs");
    expect(goPermissionSeeds).not.toContain("system:configs");
    expect(goPermissionSeeds).not.toContain("/system/config");
    expect(goPermissionSeeds).not.toContain("system/config");
    expect(djangoRoutes).not.toContain("configs");
    expect(permissionSeeds).not.toContain("system:configs");
    expect(hasRepoFile("frontend/src/api/system/config-api.ts")).toBe(false);
    expect(hasRepoFile("frontend/src/views/system/config/index.vue")).toBe(false);
    expect(hasRepoFile("frontend/src/styles/pages/_system-config.scss")).toBe(false);
    expect(pageStyles).not.toContain("system-config");
  });
});
