import { beforeEach, describe, expect, it, vi } from "vitest";
import { hasPerm } from "@/utils/auth";
import { hasRouteAccess } from "@/utils/route-access";

const userInfo = vi.hoisted(
  () => ({}) as { roles?: string[]; perms?: string[]; [key: string]: unknown }
);

vi.mock("@/store/modules/user-store", () => ({
  useUserStoreHook: () => ({
    userInfo,
  }),
}));

vi.mock("@/router", () => ({
  default: {
    currentRoute: { value: { fullPath: "/" } },
    push: vi.fn(),
  },
}));

describe("hasPerm", () => {
  beforeEach(() => {
    Object.keys(userInfo).forEach((key) => {
      delete (userInfo as Record<string, unknown>)[key];
    });
  });

  it("returns false instead of throwing when user info is empty", () => {
    expect(() => hasPerm("system:user:add")).not.toThrow();
    expect(hasPerm("system:user:add")).toBe(false);
  });

  it("grants every button and route to ROOT without explicit perms", () => {
    userInfo.roles = ["ROOT"];
    userInfo.perms = [];

    expect(hasPerm("system:users:add")).toBe(true);
    expect(hasPerm("system:roles:delete")).toBe(true);
    expect(
      hasRouteAccess([{ meta: { perms: ["system:roles:delete"], roles: ["admin"] } }], {
        userPerms: userInfo.perms ?? [],
        userRoles: userInfo.roles ?? [],
      })
    ).toBe(true);
  });

  it("only grants explicitly authorized buttons to a regular role", () => {
    userInfo.roles = ["EDITOR"];
    userInfo.perms = ["system:users:query"];

    expect(hasPerm("system:users:query")).toBe(true);
    expect(hasPerm("system:users:add")).toBe(false);
    expect(hasPerm("system:roles:delete")).toBe(false);
  });

  it("denies every button when roles and perms are empty", () => {
    userInfo.roles = [];
    userInfo.perms = [];

    expect(hasPerm("system:users:query")).toBe(false);
    expect(hasPerm(["system:users:query", "system:roles:delete"])).toBe(false);
    expect(hasPerm("ROOT", "role")).toBe(false);
  });
});
