import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import NoticeAPI, { type NoticeDetailVO, type NoticePageVO } from "@/api/system/notice-api";
import Notification from "@/components/Notification/index.vue";
import { cleanupRealtimeConnections, getRealtimeConnection } from "@/plugins/realtime";
import { AuthStorage } from "@/utils/auth";

const mocks = vi.hoisted(() => ({
  routerPush: vi.fn(),
}));

vi.mock("@/router", () => ({
  default: { push: mocks.routerPush },
}));

const ElDialogStub = defineComponent({
  name: "ElDialog",
  inheritAttrs: false,
  props: {
    modelValue: Boolean,
    title: String,
  },
  setup(props, { slots }) {
    return () =>
      h(
        "div",
        {
          class: "el-dialog-stub",
          "data-open": String(Boolean(props.modelValue)),
          "data-title": props.title ?? "",
        },
        slots.default?.()
      );
  },
});

const globalStubs = {
  "el-badge": { template: "<div class='el-badge-stub'><slot /></div>" },
  "el-button": true,
  "el-dialog": ElDialogStub,
  "el-divider": true,
  "el-dropdown": {
    template: "<div class='el-dropdown-stub'><slot /><slot name='dropdown' /></div>",
  },
  "el-empty": true,
  "el-link": {
    emits: ["click"],
    template: "<a class='el-link-stub' @click=\"$emit('click')\"><slot /></a>",
  },
  "el-tag": true,
  "el-text": {
    emits: ["click"],
    template: "<span class='el-text-stub' @click=\"$emit('click')\"><slot /></span>",
  },
};

interface NotificationVm {
  noticeList: NoticePageVO[];
  noticeDialogVisible: boolean;
  noticeDetail: NoticeDetailVO | null;
}

interface MockSseStream {
  response: Response;
  enqueue: (text: string) => void;
  close: () => void;
}

const wrappers: VueWrapper[] = [];
let unhandledRejections: unknown[] = [];
let fetchMock: ReturnType<typeof vi.fn>;
let streams: MockSseStream[] = [];
let notificationMock: ReturnType<typeof vi.fn>;

function recordUnhandledRejection(reason: unknown) {
  unhandledRejections.push(reason);
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function makeNotice(id: string, title: string): NoticePageVO {
  return { id, title, type: 1, publishTime: "2026-01-01 10:00:00" };
}

function pageOf(list: NoticePageVO[]) {
  return { list, total: list.length };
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
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  let closed = false;
  const stream = new ReadableStream<Uint8Array>({
    start(streamController) {
      controller = streamController;
    },
  });
  const failAborted = () => {
    if (closed) return;
    closed = true;
    try {
      controller.error(new DOMException("Aborted", "AbortError"));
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
      controller.enqueue(encoder.encode(text));
    },
    close() {
      if (closed) return;
      closed = true;
      controller.close();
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

function mountNotification() {
  const wrapper = mount(Notification, {
    global: {
      stubs: globalStubs,
      directives: { loading: () => undefined },
    },
  });
  wrappers.push(wrapper);
  return wrapper;
}

function stateOf(wrapper: VueWrapper): NotificationVm {
  return wrapper.vm as unknown as NotificationVm;
}

async function flushAsync() {
  await flushPromises();
  await nextTick();
}

async function flushMicrotasks() {
  for (let index = 0; index < 10; index += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function sendSseEvent(stream: MockSseStream, event: string, data: Record<string, unknown>) {
  stream.enqueue(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`);
}

async function clickNotice(wrapper: VueWrapper, title: string) {
  const target = wrapper.findAll(".el-text-stub").find((item) => item.text() === title);
  if (!target) {
    throw new Error(`notice title not found: ${title}`);
  }
  await target.trigger("click");
}

async function clickReadAll(wrapper: VueWrapper) {
  const target = wrapper.findAll(".el-link-stub").find((item) => item.text().includes("全部已读"));
  if (!target) {
    throw new Error("read-all link not found");
  }
  await target.trigger("click");
}

describe("Notification 异步错误与在途竞态处理", () => {
  beforeEach(() => {
    unhandledRejections = [];
    streams = [];
    process.on("unhandledRejection", recordUnhandledRejection);
    mocks.routerPush.mockReset();
    vi.stubGlobal("useI18n", () => ({ t: (key: string) => key }));
    notificationMock = vi.fn();
    vi.stubGlobal("ElNotification", notificationMock);
    vi.stubEnv("VITE_APP_BASE_API", "");
    vi.stubEnv("VITE_APP_API_VERSION", "v1");
    vi.spyOn(NoticeAPI, "getMyNoticePage").mockResolvedValue(pageOf([]));
    vi.spyOn(NoticeAPI, "getDetail").mockResolvedValue({});
    vi.spyOn(NoticeAPI, "readAll").mockResolvedValue(undefined as never);
    AuthStorage.setTokens("stream-token", "refresh-token", true);
    fetchMock = createDefaultFetchMock();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    process.off("unhandledRejection", recordUnhandledRejection);
    wrappers.splice(0).forEach((wrapper) => wrapper.unmount());
    cleanupRealtimeConnections();
    AuthStorage.clearAuth();
    vi.useRealTimers();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
  });

  it("挂载拉取失败时静默收口且列表保持为空", async () => {
    vi.mocked(NoticeAPI.getMyNoticePage).mockRejectedValue(new Error("通知查询失败"));
    const wrapper = mountNotification();
    await flushAsync();

    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(1);
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledWith({
      pageNum: 1,
      pageSize: 5,
      isRead: 0,
    });
    expect(stateOf(wrapper).noticeList).toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0][0]).toContain("/api/v1/system/notices/stream");
    expect(fetchMock.mock.calls[0][1]).toMatchObject({
      method: "GET",
      headers: {
        Authorization: "Bearer stream-token",
        Accept: "text/event-stream",
      },
    });
    expect(unhandledRejections).toEqual([]);
  });

  it("收到发布事件后按 ID 去重入列并仅弹窗一次，撤回事件移除通知", async () => {
    const wrapper = mountNotification();
    await flushAsync();
    expect(streams).toHaveLength(1);

    sendSseEvent(streams[0], "notice.published", {
      id: 501,
      title: "实时通知",
      type: 1,
      publishTime: "2026-12-23 10:00:00",
    });
    await flushAsync();

    expect(stateOf(wrapper).noticeList).toEqual([
      {
        id: "501",
        title: "实时通知",
        type: 1,
        publishTime: "2026-12-23 10:00:00",
      },
    ]);
    expect(notificationMock).toHaveBeenCalledTimes(1);
    expect(notificationMock).toHaveBeenCalledWith(
      expect.objectContaining({
        message: "实时通知",
        type: "success",
      })
    );

    sendSseEvent(streams[0], "notice.published", {
      id: "501",
      title: "重复通知",
      type: 1,
      publishTime: "2026-12-23 10:00:00",
    });
    await flushAsync();
    expect(stateOf(wrapper).noticeList).toHaveLength(1);
    expect(notificationMock).toHaveBeenCalledTimes(1);

    sendSseEvent(streams[0], "notice.revoked", { id: 501 });
    await flushAsync();
    expect(stateOf(wrapper).noticeList).toEqual([]);
  });

  it("初始快照与实时发布并发时按 ID 合并并保留推送新增", async () => {
    const snapshot = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(snapshot.promise);
    const wrapper = mountNotification();
    await flushAsync();
    expect(streams).toHaveLength(1);

    sendSseEvent(streams[0], "notice.published", {
      id: "pushed-a",
      title: "实时通知 A",
      type: 1,
      publishTime: "2026-12-23 10:00:00",
    });
    await flushAsync();
    expect(stateOf(wrapper).noticeList.map((notice) => notice.id)).toEqual(["pushed-a"]);

    snapshot.resolve(
      pageOf([makeNotice("snapshot-a", "快照通知 A"), makeNotice("pushed-a", "实时通知 A")])
    );
    await flushAsync();

    expect(stateOf(wrapper).noticeList.map((notice) => notice.id)).toEqual([
      "pushed-a",
      "snapshot-a",
    ]);
    expect(notificationMock).toHaveBeenCalledTimes(1);
  });

  it("初始快照在途时收到撤回，迟到快照不会把已撤回通知写回", async () => {
    const snapshot = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(snapshot.promise);
    const wrapper = mountNotification();
    await flushAsync();

    sendSseEvent(streams[0], "notice.revoked", { id: "revoked-a" });
    await flushAsync();
    snapshot.resolve(pageOf([makeNotice("revoked-a", "已撤回通知")]));
    await flushAsync();

    expect(stateOf(wrapper).noticeList).toEqual([]);
  });

  it.each([404, 406])("SSE 端点 %i 时静默停止且只请求一次，不影响未读列表", async (status) => {
    const notice = makeNotice("notice-a", "通知 A");
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf([notice]));
    vi.useFakeTimers();
    fetchMock.mockResolvedValue(fakeResponse(status));
    const wrapper = mountNotification();
    await flushMicrotasks();
    await vi.advanceTimersByTimeAsync(100_000);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(1);
    expect(notificationMock).not.toHaveBeenCalled();
    expect(stateOf(wrapper).noticeList).toEqual([notice]);
    expect(unhandledRejections).toEqual([]);
  });

  it("SSE 401 且令牌未更新时不重连", async () => {
    vi.useFakeTimers();
    fetchMock.mockResolvedValue(fakeResponse(401));
    mountNotification();
    await flushMicrotasks();
    await vi.advanceTimersByTimeAsync(100_000);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(1);
  });

  it("SSE 401 且令牌连续轮换时可多次重建连接", async () => {
    vi.useFakeTimers();
    let callCount = 0;
    fetchMock.mockImplementation((_url: RequestInfo | URL, init?: RequestInit) => {
      callCount += 1;
      if (callCount === 1) {
        AuthStorage.setTokens("stream-token-new", "refresh-token", true);
        return Promise.resolve(fakeResponse(401));
      }
      if (callCount === 2) {
        AuthStorage.setTokens("stream-token-newer", "refresh-token", true);
        return Promise.resolve(fakeResponse(401));
      }
      const stream = createSseResponse(init?.signal);
      streams.push(stream);
      return Promise.resolve(stream.response);
    });
    mountNotification();
    await flushMicrotasks();
    await vi.advanceTimersByTimeAsync(100_000);

    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1][1]).toMatchObject({
      headers: { Authorization: "Bearer stream-token-new" },
    });
    expect(fetchMock.mock.calls[2][1]).toMatchObject({
      headers: { Authorization: "Bearer stream-token-newer" },
    });
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(2);
  });

  it("收到 stream.closed auth_invalid 时在令牌连续轮换后持续重建连接", async () => {
    mountNotification();
    await flushAsync();
    expect(streams).toHaveLength(1);

    AuthStorage.setTokens("stream-token-new", "refresh-token", true);
    sendSseEvent(streams[0], "stream.closed", { reason: "auth_invalid" });
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(streams).toHaveLength(2);

    AuthStorage.setTokens("stream-token-newer", "refresh-token", true);
    sendSseEvent(streams[1], "stream.closed", { reason: "auth_invalid" });
    await flushAsync();
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(streams).toHaveLength(3);
  });

  it("网络错误按指数退避最多重试 3 次，重连成功后刷新快照", async () => {
    vi.useFakeTimers();
    fetchMock.mockRejectedValueOnce(new Error("network down"));
    mountNotification();
    await flushMicrotasks();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(1000);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await flushMicrotasks();
    expect(streams).toHaveLength(1);
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(2);
  });

  it("网络错误重试 3 次耗尽后停止并刷新一次快照", async () => {
    vi.useFakeTimers();
    fetchMock.mockRejectedValue(new Error("network down"));
    mountNotification();
    await flushMicrotasks();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1000);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(2000);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(4000);
    expect(fetchMock).toHaveBeenCalledTimes(4);
    await flushMicrotasks();

    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(100_000);
    expect(fetchMock).toHaveBeenCalledTimes(4);
    expect(unhandledRejections).toEqual([]);
  });

  it("卸载与 cleanupRealtimeConnections 均中断 SSE 流并注销实例", async () => {
    const wrapper = mountNotification();
    await flushAsync();
    expect(streams).toHaveLength(1);
    expect(fetchMock.mock.calls[0][1].signal.aborted).toBe(false);
    expect(getRealtimeConnection("noticeStream")).toBeDefined();

    wrapper.unmount();
    expect(fetchMock.mock.calls[0][1].signal.aborted).toBe(true);
    expect(getRealtimeConnection("noticeStream")).toBeUndefined();

    mountNotification();
    await flushAsync();
    expect(streams).toHaveLength(2);
    expect(fetchMock.mock.calls[1][1].signal.aborted).toBe(false);

    cleanupRealtimeConnections();
    expect(fetchMock.mock.calls[1][1].signal.aborted).toBe(true);
    expect(unhandledRejections).toEqual([]);
  });

  it("点击通知详情失败时不打开弹窗且不移除通知", async () => {
    const notice = makeNotice("notice-a", "通知 A");
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf([notice]));
    vi.mocked(NoticeAPI.getDetail).mockRejectedValue(new Error("详情查询失败"));
    const wrapper = mountNotification();
    await flushAsync();

    await clickNotice(wrapper, "通知 A");
    await flushAsync();

    expect(NoticeAPI.getDetail).toHaveBeenCalledTimes(1);
    expect(NoticeAPI.getDetail).toHaveBeenCalledWith("notice-a");
    const state = stateOf(wrapper);
    expect(state.noticeDialogVisible).toBe(false);
    expect(state.noticeDetail).toBeNull();
    expect(state.noticeList).toEqual([notice]);
    expect(unhandledRejections).toEqual([]);
  });

  it("连续点击通知 A、B 且 A 迟到返回时仅展示 B 的详情", async () => {
    const noticeA = makeNotice("notice-a", "通知 A");
    const noticeB = makeNotice("notice-b", "通知 B");
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf([noticeA, noticeB]));
    const detailA = deferred<NoticeDetailVO>();
    const detailB = deferred<NoticeDetailVO>();
    vi.mocked(NoticeAPI.getDetail).mockImplementation((id: string) =>
      id === "notice-a" ? detailA.promise : detailB.promise
    );
    const wrapper = mountNotification();
    await flushAsync();

    await clickNotice(wrapper, "通知 A");
    await clickNotice(wrapper, "通知 B");
    expect(NoticeAPI.getDetail).toHaveBeenNthCalledWith(1, "notice-a");
    expect(NoticeAPI.getDetail).toHaveBeenNthCalledWith(2, "notice-b");

    const payloadB: NoticeDetailVO = {
      id: "notice-b",
      title: "通知 B 详情",
      content: "B 内容",
    };
    detailB.resolve(payloadB);
    await flushAsync();

    expect(stateOf(wrapper).noticeDialogVisible).toBe(true);
    expect(stateOf(wrapper).noticeDetail).toEqual(payloadB);
    expect(stateOf(wrapper).noticeList).toEqual([noticeA]);

    const payloadA: NoticeDetailVO = {
      id: "notice-a",
      title: "通知 A 详情",
      content: "A 内容",
    };
    detailA.resolve(payloadA);
    await flushAsync();

    expect(stateOf(wrapper).noticeDialogVisible).toBe(true);
    expect(stateOf(wrapper).noticeDetail).toEqual(payloadB);
    expect(stateOf(wrapper).noticeList).toEqual([noticeA]);
    expect(unhandledRejections).toEqual([]);
  });

  it("全部已读失败时保留列表，重试成功后清空列表", async () => {
    const notices = [makeNotice("notice-a", "通知 A"), makeNotice("notice-b", "通知 B")];
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf(notices));
    vi.mocked(NoticeAPI.readAll)
      .mockRejectedValueOnce(new Error("全部已读失败"))
      .mockResolvedValueOnce(undefined as never);
    const wrapper = mountNotification();
    await flushAsync();

    await clickReadAll(wrapper);
    await flushAsync();

    expect(NoticeAPI.readAll).toHaveBeenCalledTimes(1);
    expect(stateOf(wrapper).noticeList).toEqual(notices);
    expect(unhandledRejections).toEqual([]);

    await clickReadAll(wrapper);
    await flushAsync();

    expect(NoticeAPI.readAll).toHaveBeenCalledTimes(2);
    expect(stateOf(wrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("全部已读清空列表后，迟到的挂载列表响应不会写回旧未读项", async () => {
    const stalePage = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(stalePage.promise);
    vi.mocked(NoticeAPI.readAll).mockResolvedValueOnce(undefined as never);
    const wrapper = mountNotification();
    await flushAsync();
    expect(streams).toHaveLength(1);

    sendSseEvent(streams[0], "notice.published", {
      id: "pushed-a",
      title: "推送通知 A",
      type: 1,
      publishTime: "2026-12-23 10:00:00",
    });
    await flushAsync();
    expect(stateOf(wrapper).noticeList.map((notice) => notice.id)).toEqual(["pushed-a"]);

    await clickReadAll(wrapper);
    await flushAsync();
    expect(NoticeAPI.readAll).toHaveBeenCalledTimes(1);
    expect(stateOf(wrapper).noticeList).toEqual([]);

    stalePage.resolve(
      pageOf([makeNotice("stale-a", "旧未读通知 A"), makeNotice("stale-b", "旧未读通知 B")])
    );
    await flushAsync();

    expect(stateOf(wrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("卸载后挂载请求迟到 resolve 或 reject 不污染状态且无未捕获拒绝", async () => {
    const lateResolve = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(lateResolve.promise);
    const resolveWrapper = mountNotification();
    resolveWrapper.unmount();

    lateResolve.resolve(pageOf([makeNotice("late-a", "迟到通知 A")]));
    await flushAsync();

    expect(stateOf(resolveWrapper).noticeList).toEqual([]);

    const lateReject = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(lateReject.promise);
    const rejectWrapper = mountNotification();
    rejectWrapper.unmount();

    lateReject.reject(new Error("卸载后查询失败"));
    await flushAsync();

    expect(stateOf(rejectWrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("卸载后详情请求迟到 resolve 或 reject 不污染状态且无未捕获拒绝", async () => {
    const notice = makeNotice("notice-a", "通知 A");
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf([notice]));
    const detailResolve = deferred<NoticeDetailVO>();
    vi.mocked(NoticeAPI.getDetail).mockReturnValueOnce(detailResolve.promise);
    const resolveWrapper = mountNotification();
    await flushAsync();
    await clickNotice(resolveWrapper, "通知 A");
    resolveWrapper.unmount();

    detailResolve.resolve({ id: "notice-a", title: "迟到详情", content: "迟到内容" });
    await flushAsync();

    expect(stateOf(resolveWrapper).noticeDialogVisible).toBe(false);
    expect(stateOf(resolveWrapper).noticeDetail).toBeNull();
    expect(stateOf(resolveWrapper).noticeList).toEqual([notice]);

    const detailReject = deferred<NoticeDetailVO>();
    vi.mocked(NoticeAPI.getDetail).mockReturnValueOnce(detailReject.promise);
    const rejectWrapper = mountNotification();
    await flushAsync();
    await clickNotice(rejectWrapper, "通知 A");
    rejectWrapper.unmount();

    detailReject.reject(new Error("卸载后详情失败"));
    await flushAsync();

    expect(stateOf(rejectWrapper).noticeDialogVisible).toBe(false);
    expect(stateOf(rejectWrapper).noticeDetail).toBeNull();
    expect(stateOf(rejectWrapper).noticeList).toEqual([notice]);
    expect(unhandledRejections).toEqual([]);
  });

  it("卸载后全部已读请求迟到 resolve 或 reject 不清空列表且无未捕获拒绝", async () => {
    const notices = [makeNotice("notice-a", "通知 A"), makeNotice("notice-b", "通知 B")];
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf(notices));
    const readAllResolve = deferred<Awaited<ReturnType<typeof NoticeAPI.readAll>>>();
    vi.mocked(NoticeAPI.readAll).mockReturnValueOnce(readAllResolve.promise);
    const resolveWrapper = mountNotification();
    await flushAsync();
    await clickReadAll(resolveWrapper);
    resolveWrapper.unmount();

    readAllResolve.resolve(undefined as never);
    await flushAsync();

    expect(stateOf(resolveWrapper).noticeList).toEqual(notices);

    const readAllReject = deferred<Awaited<ReturnType<typeof NoticeAPI.readAll>>>();
    vi.mocked(NoticeAPI.readAll).mockReturnValueOnce(readAllReject.promise);
    const rejectWrapper = mountNotification();
    await flushAsync();
    await clickReadAll(rejectWrapper);
    rejectWrapper.unmount();

    readAllReject.reject(new Error("卸载后全部已读失败"));
    await flushAsync();

    expect(stateOf(rejectWrapper).noticeList).toEqual(notices);
    expect(unhandledRejections).toEqual([]);
  });
});
