import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AUTH_KEYS } from "@/constants";

const mocks = vi.hoisted(() => ({
  currentRoute: {
    value: {
      fullPath: "/system/user?page=2",
      path: "/system/user",
    },
  },
  push: vi.fn(),
  resetAllState: vi.fn(),
}));

vi.mock("@/router", () => ({
  default: {
    afterEach: vi.fn(),
    beforeEach: vi.fn(),
    currentRoute: mocks.currentRoute,
    push: mocks.push,
  },
}));

vi.mock("@/store", () => ({
  usePermissionStore: () => ({
    isRouteGenerated: true,
    generateRoutes: vi.fn(),
  }),
  useUserStore: () => ({
    isLoggedIn: () => true,
    resetAllState: mocks.resetAllState,
    userInfo: { id: "user-1", perms: [], roles: [] },
  }),
}));

vi.mock("@/utils/nprogress", () => ({
  default: { done: vi.fn(), start: vi.fn() },
}));

vi.mock("@/utils/logger", () => ({
  createLogger: () => ({ error: vi.fn() }),
}));

vi.mock("@/utils/route-access", () => ({
  hasRouteAccess: () => true,
}));

type StorageHandler = (event: StorageEvent) => Promise<void>;

const activeListeners: Array<[string, EventListenerOrEventListenerObject]> = [];

async function bindStorageSync() {
  const listenerSpy = vi.spyOn(window, "addEventListener");
  const { setupAuthStorageSync } = await import("@/plugins/permission");

  setupAuthStorageSync();

  const binding = listenerSpy.mock.calls.find(([type]) => type === "storage");
  expect(binding).toBeDefined();
  activeListeners.push(binding as [string, EventListenerOrEventListenerObject]);

  return {
    handler: binding?.[1] as unknown as StorageHandler,
    listenerSpy,
    setupAuthStorageSync,
  };
}

function storageEvent(overrides: Partial<StorageEventInit> = {}): StorageEvent {
  return new StorageEvent("storage", {
    key: AUTH_KEYS.ACCESS_TOKEN,
    newValue: null,
    storageArea: window.localStorage,
    ...overrides,
  });
}

function createJwt(userId: string, tokenMarker: string): string {
  const payload = Buffer.from(JSON.stringify({ user_id: userId }), "utf8").toString("base64url");
  return `header.${payload}.${tokenMarker}`;
}

describe("setupAuthStorageSync", () => {
  beforeEach(() => {
    vi.resetModules();
    vi.clearAllMocks();
    localStorage.clear();
    sessionStorage.clear();
    mocks.currentRoute.value = {
      fullPath: "/system/user?page=2",
      path: "/system/user",
    };
  });

  afterEach(() => {
    activeListeners.splice(0).forEach(([type, listener]) => {
      window.removeEventListener(type, listener);
    });
    vi.restoreAllMocks();
  });

  it("resets state and redirects when another tab removes the access token", async () => {
    const { handler } = await bindStorageSync();

    await handler(storageEvent());

    expect(mocks.resetAllState).toHaveBeenCalledWith({ clearStorage: false });
    expect(mocks.push).toHaveBeenCalledWith("/login?redirect=%2Fsystem%2Fuser%3Fpage%3D2");
  });

  it("resets state and redirects when another tab clears localStorage", async () => {
    const { handler } = await bindStorageSync();

    await handler(storageEvent({ key: null, newValue: null }));

    expect(mocks.resetAllState).toHaveBeenCalledWith({ clearStorage: false });
    expect(mocks.push).toHaveBeenCalledWith("/login?redirect=%2Fsystem%2Fuser%3Fpage%3D2");
  });

  it.each(["/login", "/oidc/callback", "/403"])(
    "only resets state without redirecting on whitelist route %s",
    async (path) => {
      mocks.currentRoute.value = { fullPath: path, path };
      const { handler } = await bindStorageSync();

      await handler(storageEvent());

      expect(mocks.resetAllState).toHaveBeenCalledWith({ clearStorage: false });
      expect(mocks.push).not.toHaveBeenCalled();
    }
  );

  it.each([
    ["unrelated key", { key: "other-key", newValue: null }],
    ["session storage", { storageArea: window.sessionStorage }],
  ])("ignores %s events", async (_label, overrides) => {
    const { handler } = await bindStorageSync();
    await handler(storageEvent(overrides));

    expect(mocks.resetAllState).not.toHaveBeenCalled();
    expect(mocks.push).not.toHaveBeenCalled();
  });

  it("ignores same-account token rotation so silent refresh keeps memory state", async () => {
    const { handler } = await bindStorageSync();
    await handler(
      storageEvent({
        oldValue: createJwt("user-1", "old"),
        newValue: createJwt("user-1", "new"),
      })
    );

    expect(mocks.resetAllState).not.toHaveBeenCalled();
    expect(mocks.push).not.toHaveBeenCalled();
  });

  it("resets memory and reloads home when another tab switches account", async () => {
    const { handler } = await bindStorageSync();
    await handler(
      storageEvent({
        oldValue: createJwt("user-1", "old"),
        newValue: createJwt("user-2", "new"),
      })
    );

    expect(mocks.resetAllState).toHaveBeenCalledWith({ clearStorage: false });
    expect(mocks.push).toHaveBeenCalledWith("/");
  });

  it("treats unparsable token payload as account change", async () => {
    const { handler } = await bindStorageSync();
    await handler(
      storageEvent({
        oldValue: "not-a-jwt",
        newValue: "fresh-token",
      })
    );

    expect(mocks.resetAllState).toHaveBeenCalledWith({ clearStorage: false });
    expect(mocks.push).toHaveBeenCalledWith("/");
  });

  it("binds the storage listener only once across repeated calls", async () => {
    const { listenerSpy, setupAuthStorageSync } = await bindStorageSync();

    setupAuthStorageSync();
    setupAuthStorageSync();

    expect(listenerSpy.mock.calls.filter(([type]) => type === "storage")).toHaveLength(1);
  });
});
