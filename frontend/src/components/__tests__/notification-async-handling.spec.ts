import type { IMessage } from "@stomp/stompjs";
import type { Ref } from "vue";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import NoticeAPI, { type NoticeDetailVO, type NoticePageVO } from "@/api/system/notice-api";
import Notification from "@/components/Notification/index.vue";

const mocks = vi.hoisted(() => ({
  routerPush: vi.fn(),
  subscribe: vi.fn(),
  unsubscribe: vi.fn(),
  isConnected: null as Ref<boolean> | null,
}));

vi.mock("@/router", () => ({
  default: { push: mocks.routerPush },
}));

vi.mock("@/composables/websocket/useStomp", async () => {
  const { ref } = await import("vue");
  const isConnected = ref(false);
  mocks.isConnected = isConnected;
  return {
    useStomp: () => ({
      isConnected,
      subscribe: mocks.subscribe,
      unsubscribe: mocks.unsubscribe,
      connect: vi.fn(),
      disconnect: vi.fn(),
    }),
  };
});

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

const wrappers: VueWrapper[] = [];
let unhandledRejections: unknown[] = [];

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

function setStompConnected(connected: boolean) {
  if (!mocks.isConnected) {
    throw new Error("stomp connection ref not initialized");
  }
  mocks.isConnected.value = connected;
}

function receiveNotification(payload: Record<string, unknown>) {
  const subscribeCall = mocks.subscribe.mock.calls.find(
    ([destination]) => destination === "/user/queue/message"
  );
  const onMessage = subscribeCall?.[1] as ((message: IMessage) => void) | undefined;
  if (!onMessage) {
    throw new Error("notification subscription callback not registered");
  }
  onMessage({ body: JSON.stringify(payload) } as IMessage);
}

describe("Notification 异步错误与在途竞态处理", () => {
  beforeEach(() => {
    unhandledRejections = [];
    process.on("unhandledRejection", recordUnhandledRejection);
    setStompConnected(false);
    mocks.routerPush.mockReset();
    mocks.subscribe.mockReset();
    mocks.unsubscribe.mockReset();
    vi.stubGlobal("useI18n", () => ({ t: (key: string) => key }));
    vi.stubGlobal("ElNotification", vi.fn());
    vi.spyOn(NoticeAPI, "getMyNoticePage").mockResolvedValue(pageOf([]));
    vi.spyOn(NoticeAPI, "getDetail").mockResolvedValue({});
    vi.spyOn(NoticeAPI, "readAll").mockResolvedValue(undefined as never);
  });

  afterEach(() => {
    process.off("unhandledRejection", recordUnhandledRejection);
    wrappers.splice(0).forEach((wrapper) => wrapper.unmount());
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("挂载拉取失败时静默收口且列表保持为空", async () => {
    vi.mocked(NoticeAPI.getMyNoticePage).mockRejectedValue(new Error("通知查询失败"));
    const wrapper = mountNotification();
    await flushPromises();

    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(1);
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledWith({
      pageNum: 1,
      pageSize: 5,
      isRead: 0,
    });
    expect(stateOf(wrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("点击通知详情失败时不打开弹窗且不移除通知", async () => {
    const notice = makeNotice("notice-a", "通知 A");
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf([notice]));
    vi.mocked(NoticeAPI.getDetail).mockRejectedValue(new Error("详情查询失败"));
    const wrapper = mountNotification();
    await flushPromises();

    await clickNotice(wrapper, "通知 A");
    await flushPromises();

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
    await flushPromises();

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
    await flushPromises();

    expect(stateOf(wrapper).noticeDialogVisible).toBe(true);
    expect(stateOf(wrapper).noticeDetail).toEqual(payloadB);
    expect(stateOf(wrapper).noticeList).toEqual([noticeA]);

    const payloadA: NoticeDetailVO = {
      id: "notice-a",
      title: "通知 A 详情",
      content: "A 内容",
    };
    detailA.resolve(payloadA);
    await flushPromises();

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
    await flushPromises();

    await clickReadAll(wrapper);
    await flushPromises();

    expect(NoticeAPI.readAll).toHaveBeenCalledTimes(1);
    expect(stateOf(wrapper).noticeList).toEqual(notices);
    expect(unhandledRejections).toEqual([]);

    await clickReadAll(wrapper);
    await flushPromises();

    expect(NoticeAPI.readAll).toHaveBeenCalledTimes(2);
    expect(stateOf(wrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("全部已读清空列表后，迟到的挂载列表响应不会写回旧未读项", async () => {
    const stalePage = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(stalePage.promise);
    vi.mocked(NoticeAPI.readAll).mockResolvedValueOnce(undefined as never);
    const wrapper = mountNotification();

    setStompConnected(true);
    await nextTick();
    const pushedNotice = makeNotice("pushed-a", "推送通知 A");
    receiveNotification({
      id: pushedNotice.id,
      title: pushedNotice.title,
      type: pushedNotice.type,
      publishTime: pushedNotice.publishTime,
    });
    await nextTick();
    expect(stateOf(wrapper).noticeList).toEqual([pushedNotice]);

    await clickReadAll(wrapper);
    await flushPromises();
    expect(NoticeAPI.readAll).toHaveBeenCalledTimes(1);
    expect(stateOf(wrapper).noticeList).toEqual([]);

    stalePage.resolve(
      pageOf([makeNotice("stale-a", "旧未读通知 A"), makeNotice("stale-b", "旧未读通知 B")])
    );
    await flushPromises();

    expect(stateOf(wrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("卸载后挂载请求迟到 resolve 或 reject 不污染状态且无未捕获拒绝", async () => {
    const lateResolve = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(lateResolve.promise);
    const resolveWrapper = mountNotification();
    resolveWrapper.unmount();

    lateResolve.resolve(pageOf([makeNotice("late-a", "迟到通知 A")]));
    await flushPromises();

    expect(stateOf(resolveWrapper).noticeList).toEqual([]);

    const lateReject = deferred<PageResult<NoticePageVO[]>>();
    vi.mocked(NoticeAPI.getMyNoticePage).mockReturnValueOnce(lateReject.promise);
    const rejectWrapper = mountNotification();
    rejectWrapper.unmount();

    lateReject.reject(new Error("卸载后查询失败"));
    await flushPromises();

    expect(stateOf(rejectWrapper).noticeList).toEqual([]);
    expect(unhandledRejections).toEqual([]);
  });

  it("卸载后详情请求迟到 resolve 或 reject 不污染状态且无未捕获拒绝", async () => {
    const notice = makeNotice("notice-a", "通知 A");
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue(pageOf([notice]));
    const detailResolve = deferred<NoticeDetailVO>();
    vi.mocked(NoticeAPI.getDetail).mockReturnValueOnce(detailResolve.promise);
    const resolveWrapper = mountNotification();
    await flushPromises();
    await clickNotice(resolveWrapper, "通知 A");
    resolveWrapper.unmount();

    detailResolve.resolve({ id: "notice-a", title: "迟到详情", content: "迟到内容" });
    await flushPromises();

    expect(stateOf(resolveWrapper).noticeDialogVisible).toBe(false);
    expect(stateOf(resolveWrapper).noticeDetail).toBeNull();
    expect(stateOf(resolveWrapper).noticeList).toEqual([notice]);

    const detailReject = deferred<NoticeDetailVO>();
    vi.mocked(NoticeAPI.getDetail).mockReturnValueOnce(detailReject.promise);
    const rejectWrapper = mountNotification();
    await flushPromises();
    await clickNotice(rejectWrapper, "通知 A");
    rejectWrapper.unmount();

    detailReject.reject(new Error("卸载后详情失败"));
    await flushPromises();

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
    await flushPromises();
    await clickReadAll(resolveWrapper);
    resolveWrapper.unmount();

    readAllResolve.resolve(undefined as never);
    await flushPromises();

    expect(stateOf(resolveWrapper).noticeList).toEqual(notices);

    const readAllReject = deferred<Awaited<ReturnType<typeof NoticeAPI.readAll>>>();
    vi.mocked(NoticeAPI.readAll).mockReturnValueOnce(readAllReject.promise);
    const rejectWrapper = mountNotification();
    await flushPromises();
    await clickReadAll(rejectWrapper);
    rejectWrapper.unmount();

    readAllReject.reject(new Error("卸载后全部已读失败"));
    await flushPromises();

    expect(stateOf(rejectWrapper).noticeList).toEqual(notices);
    expect(unhandledRejections).toEqual([]);
  });
});
