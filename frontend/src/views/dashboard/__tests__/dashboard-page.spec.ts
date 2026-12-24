import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import Dashboard from "../index.vue";
import LogAPI from "@/api/system/log-api";
import NoticeAPI from "@/api/system/notice-api";

const userInfo = vi.hoisted(() => ({
  username: "admin",
  name: "管理员",
  avatar: "",
  roles: [] as string[],
  perms: [] as string[],
}));

vi.mock("@/store/modules/user-store", () => ({
  useUserStore: () => ({ userInfo }),
  useUserStoreHook: () => ({ userInfo }),
}));

vi.mock("@/store/modules/tags-view-store", () => ({
  useTagsViewStore: () => ({ visitedViews: [] }),
}));

vi.mock("@/composables/layout/useLayoutMenu", () => ({
  useLayoutMenu: () => ({ routes: { value: [] } }),
}));

vi.mock("@/router", () => ({
  default: {
    currentRoute: { value: { fullPath: "/dashboard" } },
    push: vi.fn(),
  },
}));

vi.mock("@/api/system/log-api", () => ({
  default: {
    getVisitStats: vi.fn(),
    getPage: vi.fn(),
  },
}));

vi.mock("@/api/system/notice-api", () => ({
  default: {
    getMyNoticePage: vi.fn(),
  },
}));

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: "/", component: { template: "<div />" } }],
});

const ElButtonStub = defineComponent({
  template: "<button><slot /></button>",
});

const ElTagStub = defineComponent({
  template: "<span class='el-tag-stub'><slot /></span>",
});

const stats = {
  totalCount: 10,
  todayCount: 2,
  weekCount: 6,
  monthCount: 8,
  successCount: 9,
  failCount: 1,
  avgExecutionTime: 12,
  topUsers: [],
  topPaths: [],
};

const useNowMock = vi.fn();
const useDateFormatMock = vi.fn();

describe("dashboard permission gating", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    userInfo.roles = [];
    userInfo.perms = [];
    vi.mocked(LogAPI.getVisitStats).mockResolvedValue(stats);
    vi.mocked(LogAPI.getPage).mockResolvedValue({ list: [], total: 0 });
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue({ list: [], total: 0 });
    useNowMock.mockImplementation(() => ref(new Date("2026-09-01T12:34:00")));
    useDateFormatMock.mockImplementation((_source: unknown, format: string) =>
      ref(format === "HH:mm" ? "12:34" : "2026-09-01")
    );
    (globalThis as Record<string, unknown>).useNow = useNowMock;
    (globalThis as Record<string, unknown>).useDateFormat = useDateFormatMock;
    (globalThis as Record<string, unknown>).onMounted = (callback: () => void) => callback();
  });

  it("shares one 1s clock between dashboard and hero", async () => {
    userInfo.roles = ["ROOT"];
    userInfo.perms = [];

    const wrapper = mount(Dashboard, {
      global: {
        plugins: [router],
        stubs: { "el-button": ElButtonStub, "el-tag": ElTagStub },
      },
    });
    await flushPromises();

    expect(useNowMock).toHaveBeenCalledTimes(1);
    expect(useNowMock).toHaveBeenCalledWith({ interval: 1000 });
    expect(wrapper.find(".dashboard-hero__date").text()).toBe("2026-09-01");
    expect(wrapper.find(".dashboard-hero__time").text()).toBe("12:34");
  });

  it("lets ROOT load real log stats and recent operations without explicit perms", async () => {
    userInfo.roles = ["ROOT"];
    userInfo.perms = [];

    const wrapper = mount(Dashboard, {
      global: {
        plugins: [router],
        stubs: { "el-button": ElButtonStub, "el-tag": ElTagStub },
      },
    });
    await flushPromises();

    expect(wrapper.findAll(".dashboard-metric")).toHaveLength(4);
    expect(wrapper.find(".dashboard-recent-logs").exists()).toBe(true);
    expect(LogAPI.getVisitStats).toHaveBeenCalledTimes(1);
    expect(LogAPI.getPage).toHaveBeenCalledWith({ pageNum: 1, pageSize: 6 });
  });

  it("hides log-only metrics and recent operations for users without log permission", async () => {
    userInfo.roles = ["EDITOR"];
    userInfo.perms = ["system:users:query"];

    const wrapper = mount(Dashboard, {
      global: {
        plugins: [router],
        stubs: { "el-button": ElButtonStub, "el-tag": ElTagStub },
      },
    });
    await flushPromises();

    expect(wrapper.findAll(".dashboard-metric")).toHaveLength(1);
    expect(wrapper.find(".dashboard-metrics--single").exists()).toBe(true);
    expect(wrapper.find(".dashboard-recent-logs").exists()).toBe(false);
    expect(LogAPI.getVisitStats).not.toHaveBeenCalled();
    expect(LogAPI.getPage).not.toHaveBeenCalled();
    expect(NoticeAPI.getMyNoticePage).toHaveBeenCalledTimes(1);
  });

  it("clears stats and notice loading independently while recent logs are pending", async () => {
    userInfo.roles = ["ROOT"];
    userInfo.perms = [];
    vi.mocked(NoticeAPI.getMyNoticePage).mockResolvedValue({ list: [], total: 3 });
    vi.mocked(LogAPI.getPage).mockReturnValue(new Promise(() => undefined) as never);

    const wrapper = mount(Dashboard, {
      global: {
        plugins: [router],
        stubs: { "el-button": ElButtonStub, "el-tag": ElTagStub },
      },
    });
    await flushPromises();

    expect(LogAPI.getPage).toHaveBeenCalledTimes(1);
    expect(wrapper.findAll(".dashboard-metric__value").map((node) => node.text())).toEqual([
      "2",
      "6",
      "1",
      "3",
    ]);
    expect(wrapper.findAll(".dashboard-metric__skeleton")).toHaveLength(0);
    expect(wrapper.find(".dashboard-recent-logs__skeleton").exists()).toBe(true);
  });
});
