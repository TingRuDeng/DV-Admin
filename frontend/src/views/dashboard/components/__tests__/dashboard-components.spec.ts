import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import DashboardMetricCard from "../DashboardMetricCard.vue";
import DashboardQuickActions from "../DashboardQuickActions.vue";
import DashboardUnreadNotices from "../DashboardUnreadNotices.vue";

const elButtonStub = {
  template: "<button><slot /></button>",
};

describe("dashboard components", () => {
  it("renders a real metric value", () => {
    const wrapper = mount(DashboardMetricCard, {
      props: {
        label: "角色",
        value: 3,
        icon: "users-round",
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

  it("navigates to my notices when a notice is clicked", async () => {
    const wrapper = mount(DashboardUnreadNotices, {
      props: {
        notices: [{ id: "1", title: "待读通知", publisherName: "管理员" }],
        unreadTotal: 1,
      },
      global: { stubs: { "el-button": elButtonStub } },
    });

    await wrapper.find(".dashboard-notice").trigger("click");

    expect(wrapper.emitted("navigate")?.[0]).toEqual(["/my-notice"]);
  });
});
