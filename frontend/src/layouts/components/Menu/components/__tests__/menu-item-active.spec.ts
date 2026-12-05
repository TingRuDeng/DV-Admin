/* eslint-disable vue/one-component-per-file */
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent } from "vue";
import type { RouteRecordRaw } from "vue-router";
import MenuItem from "../MenuItem.vue";

vi.mock("vue-router", async (importOriginal) => {
  const actual = await importOriginal<typeof import("vue-router")>();
  return {
    ...actual,
    useRoute: () => ({ path: "/system/users/detail", meta: {} }),
  };
});

vi.mock("@/utils/i18n", () => ({
  translateRouteTitle: (title: string) => title,
}));

const SubMenuStub = defineComponent({
  props: {
    index: { type: String, default: "" },
    dataPath: { type: String, default: "" },
  },
  template: "<div class='el-sub-menu-stub'><slot name='title' /><slot /></div>",
});

const MenuItemStub = defineComponent({
  template: "<div class='el-menu-item-stub'><slot /></div>",
});

const AppLinkStub = defineComponent({
  template: "<a class='app-link-stub'><slot /></a>",
});

describe("MenuItem active state", () => {
  it("marks a three-level parent active without duplicating the relative path", () => {
    const wrapper = mount(MenuItem, {
      props: {
        item: {
          path: "users",
          meta: { title: "用户管理", alwaysShow: true },
          children: [{ path: "detail", meta: { title: "用户详情" } }],
        } as unknown as RouteRecordRaw,
        basePath: "/system/users",
      },
      global: {
        stubs: {
          "el-sub-menu": SubMenuStub,
          "el-menu-item": MenuItemStub,
          AppLink: AppLinkStub,
        },
      },
    });

    expect(wrapper.find(".el-sub-menu-stub").classes()).toContain("has-active-child");
  });
});
