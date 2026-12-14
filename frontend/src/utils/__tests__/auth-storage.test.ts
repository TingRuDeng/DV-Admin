import { beforeEach, describe, expect, it } from "vitest";
import { AUTH_KEYS } from "@/constants";
import { Storage } from "@/utils/storage";
import { AuthStorage } from "@/utils/auth";

describe("AuthStorage rememberMe 存储策略", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
  });

  it("defaults to rememberMe=true and reads tokens from localStorage", () => {
    Storage.set(AUTH_KEYS.ACCESS_TOKEN, "local-access");
    Storage.set(AUTH_KEYS.REFRESH_TOKEN, "local-refresh");

    expect(AuthStorage.getRememberMe()).toBe(true);
    expect(AuthStorage.getAccessToken()).toBe("local-access");
    expect(AuthStorage.getRefreshToken()).toBe("local-refresh");
  });

  it("clears leftover sessionStorage tokens when rememberMe is true", () => {
    Storage.sessionSet(AUTH_KEYS.ACCESS_TOKEN, "stale-access");
    Storage.sessionSet(AUTH_KEYS.REFRESH_TOKEN, "stale-refresh");

    AuthStorage.setTokens("access-token", "refresh-token", true);

    expect(Storage.get(AUTH_KEYS.ACCESS_TOKEN)).toBe("access-token");
    expect(Storage.get(AUTH_KEYS.REFRESH_TOKEN)).toBe("refresh-token");
    expect(Storage.sessionGet(AUTH_KEYS.ACCESS_TOKEN, "")).toBe("");
    expect(Storage.sessionGet(AUTH_KEYS.REFRESH_TOKEN, "")).toBe("");
  });

  it("clears leftover localStorage tokens when rememberMe is false and reads sessionStorage", () => {
    Storage.set(AUTH_KEYS.ACCESS_TOKEN, "stale-access");
    Storage.set(AUTH_KEYS.REFRESH_TOKEN, "stale-refresh");

    AuthStorage.setTokens("session-access", "session-refresh", false);

    expect(AuthStorage.getRememberMe()).toBe(false);
    expect(AuthStorage.getAccessToken()).toBe("session-access");
    expect(AuthStorage.getRefreshToken()).toBe("session-refresh");
    expect(Storage.get(AUTH_KEYS.ACCESS_TOKEN, "")).toBe("");
    expect(Storage.get(AUTH_KEYS.REFRESH_TOKEN, "")).toBe("");
  });
});
