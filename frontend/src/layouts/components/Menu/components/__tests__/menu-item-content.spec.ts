import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import AppIcon from "@/components/AppIcon/index.vue";
import MenuItemContent from "../MenuItemContent.vue";

vi.mock("@/utils/i18n", () => ({
  translateRouteTitle: (title: string) => title,
}));

describe("MenuItemContent", () => {
  it("hides the icon for nested menu items and keeps a clean title", () => {
    const wrapper = mount(MenuItemContent, {
      props: {
        icon: "user",
        title: "用户管理",
        showIcon: false,
      },
    });

    expect(wrapper.find(".menu-icon").exists()).toBe(false);
    expect(wrapper.find(".menu-title").text()).toBe("用户管理");
    expect(wrapper.find(".menu-title").classes()).not.toContain("ml-1");
  });

  it("renders a 16px icon with the requested Phosphor weight", () => {
    const wrapper = mount(MenuItemContent, {
      props: {
        icon: "user",
        title: "用户管理",
        showIcon: true,
        weight: "duotone",
      },
    });

    const icon = wrapper.findComponent(AppIcon);
    expect(icon.exists()).toBe(true);
    expect(icon.props("size")).toBe(16);
    expect(icon.props("weight")).toBe("duotone");
    expect(icon.props("name")).toBe("user");
  });

  it("falls back to the menu icon when a title has no icon", () => {
    const wrapper = mount(MenuItemContent, {
      props: { title: "未配置图标", showIcon: true },
    });

    expect(wrapper.findComponent(AppIcon).props("name")).toBe("menu");
  });
});
