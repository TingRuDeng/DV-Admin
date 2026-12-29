import { AxiosError, type AxiosResponse } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthStorage } from "@/utils/auth";
import httpRequest from "../request";

const mocks = vi.hoisted(() => ({
  refreshToken: vi.fn<() => Promise<void>>(),
}));

vi.mock("@/store/modules/user-store", () => ({
  useUserStoreHook: () => ({
    refreshToken: mocks.refreshToken,
  }),
}));

const messageMock = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
};

let originalAdapter: typeof httpRequest.defaults.adapter;
function response(
  config: AxiosResponse["config"],
  status: number,
  data: unknown,
  headers: Record<string, string> = {}
): AxiosResponse {
  return {
    data,
    status,
    statusText: status === 200 ? "OK" : "Request Failed",
    headers,
    config,
  };
}

describe("request blob auth error handling", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    sessionStorage.clear();
    AuthStorage.setTokens("expired-token", "refresh-token", true);
    Object.values(messageMock).forEach((fn) => fn.mockReset());
    vi.stubGlobal("ElMessage", messageMock);
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    originalAdapter = httpRequest.defaults.adapter;
    mocks.refreshToken.mockImplementation(async () => {
      AuthStorage.setTokens("new-token", "new-refresh", true);
    });
  });

  afterEach(() => {
    httpRequest.defaults.adapter = originalAdapter;
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("parses blob JSON 40001, refreshes token and retries the download", async () => {
    const authHeaders: string[] = [];
    let callCount = 0;
    httpRequest.defaults.adapter = async (config) => {
      callCount += 1;
      authHeaders.push(String(config.headers?.Authorization ?? ""));
      if (callCount === 1) {
        const failedBody = new Blob(
          [JSON.stringify({ code: 40001, msg: "access token invalid" })],
          { type: "application/json" }
        );
        const failed = response(config, 401, failedBody, {
          "content-type": "application/json",
        });
        throw new AxiosError("Unauthorized", "ERR_BAD_REQUEST", config, undefined, failed);
      }
      return response(config, 200, new Blob(["file-bytes"]), {
        "content-type": "application/octet-stream",
      });
    };

    const result = await httpRequest.get("/api/v1/files/download", { responseType: "blob" });

    expect(result.data).toBeInstanceOf(Blob);
    expect(mocks.refreshToken).toHaveBeenCalledTimes(1);
    expect(callCount).toBe(2);
    expect(authHeaders[0]).toContain("expired-token");
    expect(authHeaders[1]).toContain("new-token");
  });
});
