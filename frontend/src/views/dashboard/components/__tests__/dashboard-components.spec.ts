import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import type { LogPageVO } from "@/api/system/log-api";
import NoticeAPI from "@/api/system/notice-api";
import DashboardMetricCard from "../DashboardMetricCard.vue";
import DashboardQuickActions from "../DashboardQuickActions.vue";
import DashboardRecentLogs from "../DashboardRecentLogs.vue";
import DashboardUnreadNotices from "../DashboardUnreadNotices.vue";

vi.mock("@/api/system/notice-api", () => ({
  default: { getDetail: vi.fn() },
}));

const elButtonStub = {
  template: "<button><slot /></button>",
};

const elTagStub = {
  template: "<span class='el-tag-stub'><slot /></span>",
};

describe("dashboard components", () => {
  it("renders a real metric value", () => {
    const wrapper = mount(DashboardMetricCard, {
      props: {
        label: "角色",
        value: 3,
        icon: "users",
        accent: "blue",
      },
    });

    expect(wrapper.find(".dashboard-metric__value").text()).toBe("3");
  });

  it("emits the selected shortcut path", async () => {
    const wrapper = mount(DashboardQuickActions, {
      props: { items: [{ title: "用户管理", path: "/system/user", icon: "users" }] },
    });

    await wrapper.find("button").trigger("click");

    expect(wrapper.emitted("navigate")?.[0]).toEqual(["/system/user"]);
  });

  it("shows a concise empty state when no shortcuts exist", () => {
    const wrapper = mount(DashboardQuickActions, { props: { items: [] } });

    expect(wrapper.find(".dashboard-actions__empty").text()).toBe("暂无可访问入口");
  });

  it("shows an empty state when there are no unread notices", () => {
    const wrapper = mount(DashboardUnreadNotices, {
      props: { notices: [], unreadTotal: 0 },
      global: { stubs: { "el-button": elButtonStub } },
    });

    expect(wrapper.find(".dashboard-notices__empty").text()).toBe("当前没有未读通知");
  });

  it("renders at most five unread notices with publisher metadata", () => {
    const notices = Array.from({ length: 6 }, (_, index) => ({
      id: String(index + 1),
      title: `通知 ${index + 1}`,
      publisherName: "管理员",
      publishTime: "2026-09-01 10:00:00",
    }));

    const wrapper = mount(DashboardUnreadNotices, {
      props: { notices, unreadTotal: 6 },
      global: { stubs: { "el-button": elButtonStub } },
    });

    const items = wrapper.findAll(".dashboard-notice");
    expect(items).toHaveLength(5);
    expect(items[0].find(".dashboard-notice__title").text()).toBe("通知 1");
    expect(items[0].find(".dashboard-notice__meta").text()).toContain("管理员");
  });

  it("loads the notice detail, marks it read and removes it from the list", async () => {
    vi.mocked(NoticeAPI.getDetail).mockResolvedValue({
      id: "1",
      title: "待读通知",
      content: "内容",
      publishStatus: 1,
      publisherName: "管理员",
    });
    const wrapper = mount(DashboardUnreadNotices, {
      props: {
        notices: [{ id: "1", title: "待读通知", publisherName: "管理员" }],
        unreadTotal: 1,
      },
      global: { stubs: { "el-button": elButtonStub } },
    });

    await wrapper.find(".dashboard-notice").trigger("click");
    await Promise.resolve();
    await Promise.resolve();

    expect(NoticeAPI.getDetail).toHaveBeenCalledWith("1");
    expect(wrapper.emitted("read")?.[0]).toEqual(["1"]);
    expect(wrapper.findAll(".dashboard-notice")).toHaveLength(0);
    expect(wrapper.find(".dashboard-notices__badge").text()).toBe("0");
  });

  it("renders recent operation logs with semantic status tags", () => {
    const wrapper = mount(DashboardRecentLogs, {
      props: {
        logs: [
          {
            id: 1,
            operation: "新增用户",
            username: "admin",
            createdAt: "2026-09-01 10:00:00",
            status: 1,
          },
          {
            id: 2,
            operation: "删除角色",
            username: "editor",
            createdAt: "2026-09-01 09:00:00",
            status: 0,
          },
        ] as unknown as LogPageVO[],
      },
      global: { stubs: { "el-tag": elTagStub } },
    });

    const items = wrapper.findAll(".dashboard-recent-log");
    expect(items).toHaveLength(2);
    expect(items[0].find(".dashboard-recent-log__operation").text()).toBe("新增用户");
    expect(items[0].find(".el-tag-stub").classes()).toContain("success");
    expect(items[1].find(".el-tag-stub").classes()).toContain("danger");
  });

  it("opens the full log page from the recent operations card", async () => {
    const wrapper = mount(DashboardRecentLogs, {
      props: { logs: [] },
      global: { stubs: { "el-tag": elTagStub } },
    });

    expect(wrapper.find(".dashboard-recent-logs__empty").text()).toBe("最近没有操作记录");
    await wrapper.find(".dashboard-recent-logs__all").trigger("click");

    expect(wrapper.emitted("navigate")?.[0]).toEqual(["/system/log"]);
  });

  it("hides the full log link when the log page is unreachable", () => {
    const wrapper = mount(DashboardRecentLogs, {
      props: { logs: [], canNavigateToLogs: false },
      global: { stubs: { "el-tag": elTagStub } },
    });

    expect(wrapper.find(".dashboard-recent-logs__all").exists()).toBe(false);
  });

  it("omits the operator placeholder when a log has no username", () => {
    const wrapper = mount(DashboardRecentLogs, {
      props: {
        logs: [
          {
            id: 1,
            operation: "系统任务",
            createdAt: "2026-09-01 10:00:00",
            status: 1,
          },
        ] as unknown as LogPageVO[],
      },
      global: { stubs: { "el-tag": elTagStub } },
    });

    const meta = wrapper.find(".dashboard-recent-log__meta");
    expect(meta.text()).not.toContain("—");
    expect(meta.text()).toContain("2026-09-01 10:00:00");
  });

  it("caps the recent operation list at five entries", () => {
    const logs = Array.from({ length: 6 }, (_, index) => ({
      id: index + 1,
      operation: `操作 ${index + 1}`,
      username: "admin",
      createdAt: "2026-09-01 10:00:00",
      status: 1,
    })) as unknown as LogPageVO[];

    const wrapper = mount(DashboardRecentLogs, {
      props: { logs },
      global: { stubs: { "el-tag": elTagStub } },
    });

    expect(wrapper.findAll(".dashboard-recent-log")).toHaveLength(5);
  });
});
