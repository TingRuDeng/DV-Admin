import { AxiosError, type AxiosResponse } from "axios";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import httpRequest from "../request";

const messageMock = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
};

let originalAdapter: typeof httpRequest.defaults.adapter;
let consoleError: ReturnType<typeof vi.spyOn>;

function response(config: AxiosResponse["config"], status: number, data: unknown): AxiosResponse {
  return {
    data,
    status,
    statusText: status === 200 ? "OK" : "Request Failed",
    headers: {},
    config,
  };
}

describe("request skipErrorMessage", () => {
  beforeEach(() => {
    Object.values(messageMock).forEach((fn) => fn.mockReset());
    vi.stubGlobal("ElMessage", messageMock);
    consoleError = vi.spyOn(console, "error").mockImplementation(() => undefined);
    originalAdapter = httpRequest.defaults.adapter;
  });

  afterEach(() => {
    httpRequest.defaults.adapter = originalAdapter;
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("skips business error messages while still rejecting", async () => {
    httpRequest.defaults.adapter = async (config) =>
      response(config, 200, { code: 40000, message: "业务失败" });

    await expect(httpRequest.get("/skip-business", { skipErrorMessage: true })).rejects.toThrow(
      "业务失败"
    );

    expect(messageMock.error).not.toHaveBeenCalled();
  });

  it("keeps the default business error message when the option is absent", async () => {
    httpRequest.defaults.adapter = async (config) =>
      response(config, 200, { code: 40000, message: "业务失败" });

    await expect(httpRequest.get("/default-business")).rejects.toThrow("业务失败");

    expect(messageMock.error).toHaveBeenCalledWith("业务失败");
  });

  it("skips network error messages while preserving logging and rejection", async () => {
    httpRequest.defaults.adapter = async (config) => {
      throw new AxiosError("网络连接失败", "ERR_NETWORK", config);
    };

    await expect(httpRequest.get("/skip-network", { skipErrorMessage: true })).rejects.toThrow(
      "网络连接失败"
    );

    expect(messageMock.error).not.toHaveBeenCalled();
    expect(consoleError).toHaveBeenCalled();
  });

  it("skips HTTP error messages while preserving logging and rejection", async () => {
    httpRequest.defaults.adapter = async (config) => {
      const failedResponse = response(config, 500, { code: 50000, message: "服务异常" });
      throw new AxiosError("服务异常", "ERR_BAD_RESPONSE", config, undefined, failedResponse);
    };

    await expect(httpRequest.get("/skip-http", { skipErrorMessage: true })).rejects.toMatchObject({
      message: "服务异常",
      status: 500,
    });

    expect(messageMock.error).not.toHaveBeenCalled();
    expect(consoleError).toHaveBeenCalled();
  });
});
