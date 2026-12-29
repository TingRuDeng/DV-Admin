import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useNoticeStream, type NoticeStreamController } from "@/composables/notice/useNoticeStream";
import { AuthStorage } from "@/utils/auth";

const mocks = vi.hoisted(() => ({
  refreshToken: vi.fn<() => Promise<void>>(),
}));

vi.mock("@/store/modules/user-store", () => ({
  useUserStoreHook: () => ({
    refreshToken: mocks.refreshToken,
  }),
}));

interface MockSseStream {
  response: Response;
  enqueue: (text: string) => void;
  close: () => void;
}

let fetchMock: ReturnType<typeof vi.fn>;
let streams: MockSseStream[] = [];
let controller: NoticeStreamController | null = null;

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function fakeResponse(status: number): Response {
  return {
    status,
    ok: status >= 200 && status < 300,
    body: null,
  } as Response;
}

function createSseResponse(signal?: AbortSignal | null): MockSseStream {
  const encoder = new TextEncoder();
  let streamController!: ReadableStreamDefaultController<Uint8Array>;
  let closed = false;
  const stream = new ReadableStream<Uint8Array>({
    start(controllerValue) {
      streamController = controllerValue;
    },
  });
  const failAborted = () => {
    if (closed) return;
    closed = true;
    try {
      streamController.error(new DOMException("Aborted", "AbortError"));
    } catch {
      // 流已关闭时忽略重复中断。
    }
  };
  if (signal) {
    if (signal.aborted) {
      failAborted();
    } else {
      signal.addEventListener("abort", failAborted, { once: true });
    }
  }
  return {
    response: {
      status: 200,
      ok: true,
      body: stream,
    } as Response,
    enqueue(text: string) {
      if (closed) return;
      streamController.enqueue(encoder.encode(text));
    },
    close() {
      if (closed) return;
      closed = true;
      streamController.close();
    },
  };
}

function createDefaultFetchMock() {
  return vi.fn((_url: RequestInfo | URL, init?: RequestInit) => {
    const stream = createSseResponse(init?.signal);
    streams.push(stream);
    return Promise.resolve(stream.response);
  });
}

async function flushAsync() {
  for (let index = 0; index < 10; index += 1) {
    await Promise.resolve();
  }
}

describe("useNoticeStream", () => {
  beforeEach(() => {
    streams = [];
    controller = null;
    mocks.refreshToken.mockReset();
    mocks.refreshToken.mockRejectedValue(new Error("refresh failed"));
    AuthStorage.setTokens("access-token", "refresh-token", true);
    fetchMock = createDefaultFetchMock();
    vi.stubGlobal("fetch", fetchMock);
    vi.stubEnv("VITE_APP_BASE_API", "/dev-api/");
    vi.stubEnv("VITE_APP_API_VERSION", "v1");
  });

  afterEach(() => {
    controller?.stop();
    AuthStorage.clearAuth();
    vi.useRealTimers();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it("按环境变量拼接地址并携带 Bearer 与 Accept 请求头", async () => {
    controller = useNoticeStream();
    controller.start();
    await flushAsync();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0][0]).toBe("/dev-api/api/v1/system/notices/stream");
    expect(fetchMock.mock.calls[0][1]).toMatchObject({
      method: "GET",
      headers: {
        Authorization: "Bearer access-token",
        Accept: "text/event-stream",
      },
      cache: "no-store",
    });
    expect(fetchMock.mock.calls[0][1].signal).toBeInstanceOf(AbortSignal);
  });

  it("无 API 版本时使用 /api/system/notices/stream", async () => {
    vi.stubEnv("VITE_APP_API_VERSION", "");
    controller = useNoticeStream();
    controller.start();
    await flushAsync();
    expect(fetchMock.mock.calls[0][0]).toBe("/dev-api/api/system/notices/stream");
  });

  it("增量解析分块、CRLF/CR/LF、多行 data、注释与多个事件", async () => {
    const onPublished = vi.fn();
    const onRevoked = vi.fn();
    controller = useNoticeStream({ onPublished, onRevoked });
    controller.start();
    await flushAsync();
    const stream = streams[0];

    stream.enqueue(": connected\r\n\r\nevent: notice.publi");
    await flushAsync();
    expect(onPublished).not.toHaveBeenCalled();

    stream.enqueue('shed\r\ndata: {"id":"1",\r\ndata: "title":"拆分通知"}\r\n\r\n');
    await flushAsync();
    expect(onPublished).toHaveBeenCalledTimes(1);
    expect(onPublished).toHaveBeenCalledWith({
      id: "1",
      title: "拆分通知",
    });

    stream.enqueue('event: notice.revoked\rdata: {"id":"1"}\r\r');
    await flushAsync();
    expect(onRevoked).toHaveBeenCalledTimes(1);
    expect(onRevoked).toHaveBeenCalledWith({ id: "1" });

    stream.enqueue(
      ': ping\nevent: notice.published\ndata: {"id":2,"title":"LF 通知","type":2,"publishTime":"2026-12-23T10:00:00Z"}\n\n'
    );
    await flushAsync();
    expect(onPublished).toHaveBeenCalledTimes(2);
    expect(onPublished).toHaveBeenLastCalledWith({
      id: "2",
      title: "LF 通知",
      type: 2,
      publishTime: "2026-12-23T10:00:00Z",
    });
  });

  it("忽略非法 JSON 与缺少 id 的事件", async () => {
    const onPublished = vi.fn();
    const onRevoked = vi.fn();
    controller = useNoticeStream({ onPublished, onRevoked });
    controller.start();
    await flushAsync();
    const stream = streams[0];

    stream.enqueue("event: notice.published\ndata: not-json\n\n");
    stream.enqueue('event: notice.published\ndata: {"title":"缺少 id"}\n\n');
    stream.enqueue('event: notice.revoked\ndata: {"id":""}\n\n');
    await flushAsync();

    expect(onPublished).not.toHaveBeenCalled();
    expect(onRevoked).not.toHaveBeenCalled();
  });

  it.each([404, 405, 406, 501])("状态码 %i 时静默停止且不重试", async (status) => {
    vi.useFakeTimers();
    fetchMock.mockResolvedValue(fakeResponse(status));
    const onRetryExhausted = vi.fn();
    controller = useNoticeStream({ onRetryExhausted, reconnectBaseDelayMs: 10 });
    controller.start();
    await flushAsync();
    await vi.advanceTimersByTimeAsync(10_000);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(onRetryExhausted).not.toHaveBeenCalled();
  });

  it("429 与网络错误按指数退避最多重试 3 次并在耗尽后回调一次", async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(fakeResponse(429))
      .mockRejectedValueOnce(new Error("network down"))
      .mockResolvedValueOnce(fakeResponse(429))
      .mockRejectedValueOnce(new Error("network down"));
    const onRetryExhausted = vi.fn();
    controller = useNoticeStream({
      onRetryExhausted,
      reconnectBaseDelayMs: 10,
    });
    controller.start();
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(10);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(20);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(40);
    expect(fetchMock).toHaveBeenCalledTimes(4);
    await flushAsync();

    expect(onRetryExhausted).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(fetchMock).toHaveBeenCalledTimes(4);
  });

  it("重连成功后回调 onReconnect 并重置重试计数", async () => {
    vi.useFakeTimers();
    fetchMock.mockRejectedValueOnce(new Error("network down"));
    const onReconnect = vi.fn();
    controller = useNoticeStream({
      onReconnect,
      reconnectBaseDelayMs: 10,
    });
    controller.start();
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(10);
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(streams).toHaveLength(1);
    expect(onReconnect).toHaveBeenCalledTimes(1);
  });

  it("401 且令牌未变化时停止，不重连", async () => {
    vi.useFakeTimers();
    fetchMock.mockResolvedValue(fakeResponse(401));
    const onRetryExhausted = vi.fn();
    controller = useNoticeStream({
      onRetryExhausted,
      reconnectBaseDelayMs: 10,
    });
    controller.start();
    await flushAsync();
    await vi.advanceTimersByTimeAsync(10_000);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(onRetryExhausted).not.toHaveBeenCalled();
  });

  it("多次令牌轮换可连续重建连接并触发 onReconnect", async () => {
    vi.useFakeTimers();
    const onReconnect = vi.fn();
    let callCount = 0;
    fetchMock.mockImplementation((_url: RequestInfo | URL, init?: RequestInit) => {
      callCount += 1;
      if (callCount === 1) {
        AuthStorage.setTokens("new-token", "refresh-token", true);
        return Promise.resolve(fakeResponse(401));
      }
      if (callCount === 2) {
        AuthStorage.setTokens("newer-token", "refresh-token", true);
        return Promise.resolve(fakeResponse(401));
      }
      const stream = createSseResponse(init?.signal);
      streams.push(stream);
      return Promise.resolve(stream.response);
    });
    controller = useNoticeStream({ onReconnect, reconnectBaseDelayMs: 10 });
    controller.start();
    await flushAsync();
    await vi.advanceTimersByTimeAsync(10_000);

    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1][1]).toMatchObject({
      headers: { Authorization: "Bearer new-token" },
    });
    expect(fetchMock.mock.calls[2][1]).toMatchObject({
      headers: { Authorization: "Bearer newer-token" },
    });
    expect(onReconnect).toHaveBeenCalledTimes(1);
  });

  it("stream.closed auth_invalid 在令牌未更新且刷新失败时终止", async () => {
    controller = useNoticeStream();
    controller.start();
    await flushAsync();
    expect(streams).toHaveLength(1);

    streams[0].enqueue('event: stream.closed\ndata: {"reason":"auth_invalid"}\n\n');
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(mocks.refreshToken).toHaveBeenCalledTimes(1);
  });

  it("stream.closed auth_invalid 在令牌更新后连续多次轮换续连", async () => {
    const onReconnect = vi.fn();
    controller = useNoticeStream({ onReconnect });
    controller.start();
    await flushAsync();
    expect(streams).toHaveLength(1);
    AuthStorage.setTokens("new-token", "refresh-token", true);
    streams[0].enqueue('event: stream.closed\ndata: {"reason":"auth_invalid"}\n\n');
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock.mock.calls[1][1]).toMatchObject({
      headers: { Authorization: "Bearer new-token" },
    });

    AuthStorage.setTokens("newer-token", "refresh-token", true);
    streams[1].enqueue('event: stream.closed\ndata: {"reason":"auth_invalid"}\n\n');
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[2][1]).toMatchObject({
      headers: { Authorization: "Bearer newer-token" },
    });
    expect(onReconnect).toHaveBeenCalledTimes(2);
  });

  it("静置会话令牌过期时自动刷新并续连触发 onReconnect", async () => {
    const onReconnect = vi.fn();
    mocks.refreshToken.mockImplementation(async () => {
      AuthStorage.setTokens("refreshed-token", "refresh-token-2", true);
    });
    controller = useNoticeStream({ onReconnect });
    controller.start();
    await flushAsync();
    expect(streams).toHaveLength(1);

    streams[0].enqueue('event: stream.closed\ndata: {"reason":"auth_invalid"}\n\n');
    await flushAsync();

    expect(mocks.refreshToken).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(fetchMock.mock.calls[1][1]).toMatchObject({
      headers: { Authorization: "Bearer refreshed-token" },
    });
    expect(onReconnect).toHaveBeenCalledTimes(1);
  });

  it("同一失效令牌刷新后仍未变化时终止，不循环重连", async () => {
    mocks.refreshToken.mockImplementation(async () => {
      AuthStorage.setTokens("access-token", "refresh-token", true);
    });
    controller = useNoticeStream();
    controller.start();
    await flushAsync();
    expect(streams).toHaveLength(1);

    streams[0].enqueue('event: stream.closed\ndata: {"reason":"auth_invalid"}\n\n');
    await flushAsync();
    await flushAsync();

    expect(mocks.refreshToken).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("stop 或 disconnect 中断连接并阻止后续重试", async () => {
    vi.useFakeTimers();
    const onReconnect = vi.fn();
    controller = useNoticeStream({
      onReconnect,
      reconnectBaseDelayMs: 10,
    });
    controller.start();
    await flushAsync();
    const signal = fetchMock.mock.calls[0][1].signal as AbortSignal;
    expect(signal.aborted).toBe(false);

    controller.stop();
    expect(signal.aborted).toBe(true);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(onReconnect).not.toHaveBeenCalled();

    controller.disconnect();
    expect(signal.aborted).toBe(true);
  });

  it("意外断流触发重试并在重连后继续接收事件", async () => {
    vi.useFakeTimers();
    const onPublished = vi.fn();
    const onReconnect = vi.fn();
    controller = useNoticeStream({
      onPublished,
      onReconnect,
      reconnectBaseDelayMs: 10,
    });
    controller.start();
    await flushAsync();
    streams[0].close();
    await flushAsync();

    await vi.advanceTimersByTimeAsync(10);
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(onReconnect).toHaveBeenCalledTimes(1);

    streams[1].enqueue('event: notice.published\ndata: {"id":"3","title":"重连后通知"}\n\n');
    await flushAsync();
    expect(onPublished).toHaveBeenCalledWith({
      id: "3",
      title: "重连后通知",
    });
  });

  it("onReconnect 回调异常不产生未处理拒绝且不影响流继续接收", async () => {
    vi.useFakeTimers();
    const onPublished = vi.fn();
    const onReconnect = vi.fn(() => {
      throw new Error("快照刷新失败");
    });
    controller = useNoticeStream({
      onPublished,
      onReconnect,
      reconnectBaseDelayMs: 10,
    });
    controller.start();
    await flushAsync();
    streams[0].close();
    await flushAsync();
    await vi.advanceTimersByTimeAsync(10);
    await flushAsync();

    expect(onReconnect).toHaveBeenCalledTimes(1);
    streams[1].enqueue('event: notice.published\ndata: {"id":"4"}\n\n');
    await flushAsync();
    expect(onPublished).toHaveBeenCalledWith({ id: "4" });
  });

  it("start 重复调用不会建立多条连接", async () => {
    controller = useNoticeStream();
    controller.start();
    controller.start();
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("初始连接期间停止会忽略迟到响应", async () => {
    const pending = deferred<Response>();
    fetchMock.mockReturnValueOnce(pending.promise);
    const onPublished = vi.fn();
    controller = useNoticeStream({ onPublished });
    controller.start();
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    controller.stop();
    pending.resolve(fakeResponse(200));
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(onPublished).not.toHaveBeenCalled();
  });
});
