import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent } from "vue";
import { createMemoryHistory, createRouter, useRouter, type RouteRecordRaw } from "vue-router";
import MenuItem from "../MenuItem.vue";

vi.mock("@/utils/i18n", () => ({
  translateRouteTitle: (title: string) => title,
}));

const DummyView = defineComponent({
  template: "<div />",
});

const ElMenuItemStub = defineComponent({
  props: {
    index: { type: String, default: "" },
  },
  template: "<li class='el-menu-item-stub' :data-index='index'><slot /></li>",
});

const ElSubMenuStub = defineComponent({
  props: {
    index: { type: String, default: "" },
    dataPath: { type: String, default: "" },
  },
  template:
    "<div class='el-sub-menu-stub' :data-path='dataPath'><slot name='title' /><slot /></div>",
});

const AppLinkStub = defineComponent({
  name: "AppLink",
  props: {
    to: { type: Object, required: true },
  },
  setup(props) {
    const router = useRouter();
    const navigate = () => router.push(props.to as { path: string });
    return { navigate };
  },
  template: "<a class='app-link-stub' :data-to='to.path' @click.prevent='navigate'><slot /></a>",
});

const globalStubs = {
  "el-menu-item": ElMenuItemStub,
  "el-sub-menu": ElSubMenuStub,
  AppLink: AppLinkStub,
};

async function createTestRouter() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", redirect: "/dashboard" },
      { path: "/dashboard", component: DummyView, meta: { title: "首页" } },
      { path: "/system/users", component: DummyView, meta: { title: "用户管理" } },
      { path: "/system/roles", component: DummyView, meta: { title: "角色管理" } },
    ] satisfies RouteRecordRaw[],
  });
  await router.push("/dashboard");
  await router.isReady();
  return router;
}

describe("MenuItem 渲染结构", () => {
  it("无子节点时渲染为叶子节点", async () => {
    const router = await createTestRouter();
    const wrapper = mount(MenuItem, {
      props: {
        item: {
          path: "dashboard",
          meta: { title: "首页" },
        } as unknown as RouteRecordRaw,
        basePath: "/dashboard",
      },
      global: { plugins: [router], stubs: globalStubs },
    });

    expect(wrapper.find(".el-menu-item-stub").exists()).toBe(true);
    expect(wrapper.find(".el-sub-menu-stub").exists()).toBe(false);
    expect(wrapper.find(".app-link-stub").attributes("data-to")).toBe("/dashboard");
    expect(wrapper.text()).toContain("首页");
  });

  it("仅有一个可见子节点时提升为叶子节点", async () => {
    const router = await createTestRouter();
    const wrapper = mount(MenuItem, {
      props: {
        item: {
          path: "/system",
          meta: { title: "系统管理" },
          children: [{ path: "users", meta: { title: "用户管理" } }],
        } as unknown as RouteRecordRaw,
        basePath: "/system",
      },
      global: { plugins: [router], stubs: globalStubs },
    });

    expect(wrapper.find(".el-menu-item-stub").exists()).toBe(true);
    expect(wrapper.find(".el-sub-menu-stub").exists()).toBe(false);
    expect(wrapper.find(".app-link-stub").attributes("data-to")).toBe("/system/users");
    expect(wrapper.text()).toContain("用户管理");
  });

  it("存在多个可见子节点时渲染为分组并展示全部子项", async () => {
    const router = await createTestRouter();
    const wrapper = mount(MenuItem, {
      props: {
        item: {
          path: "/system",
          meta: { title: "系统管理" },
          children: [
            { path: "users", meta: { title: "用户管理" } },
            { path: "roles", meta: { title: "角色管理" } },
          ],
        } as unknown as RouteRecordRaw,
        basePath: "/system",
      },
      global: { plugins: [router], stubs: globalStubs },
    });

    expect(wrapper.find(".el-sub-menu-stub").exists()).toBe(true);
    const links = wrapper.findAll(".app-link-stub");
    expect(links.map((link) => link.attributes("data-to"))).toEqual([
      "/system/users",
      "/system/roles",
    ]);
    expect(wrapper.text()).toContain("系统管理");
    expect(wrapper.text()).toContain("用户管理");
    expect(wrapper.text()).toContain("角色管理");
  });

  it("过滤隐藏子节点后仅保留可见子节点", async () => {
    const router = await createTestRouter();
    const wrapper = mount(MenuItem, {
      props: {
        item: {
          path: "/system",
          meta: { title: "系统管理" },
          children: [
            { path: "users", meta: { title: "用户管理" } },
            { path: "secret", meta: { title: "隐藏菜单", hidden: true } },
          ],
        } as unknown as RouteRecordRaw,
        basePath: "/system",
      },
      global: { plugins: [router], stubs: globalStubs },
    });

    expect(wrapper.find(".el-menu-item-stub").exists()).toBe(true);
    expect(wrapper.find(".el-sub-menu-stub").exists()).toBe(false);
    expect(wrapper.find(".app-link-stub").attributes("data-to")).toBe("/system/users");
    expect(wrapper.text()).toContain("用户管理");
    expect(wrapper.text()).not.toContain("隐藏菜单");
  });
});

describe("MenuItem 连续切换回归", () => {
  it("无子节点叶子菜单连续路由切换与点击不产生递归更新警告", async () => {
    const router = await createTestRouter();
    const warnings: string[] = [];
    const MenuFixture = defineComponent({
      components: { MenuItem },
      props: {
        entries: {
          type: Array as () => Array<{ item: RouteRecordRaw; basePath: string }>,
          required: true,
        },
      },
      template:
        "<div class='menu-root'><MenuItem v-for='entry in entries' :key='entry.item.path' :item='entry.item' :base-path='entry.basePath' /></div>",
    });
    const entries = [
      {
        item: { path: "dashboard", meta: { title: "首页" } } as unknown as RouteRecordRaw,
        basePath: "/dashboard",
      },
      {
        item: { path: "users", meta: { title: "用户管理" } } as unknown as RouteRecordRaw,
        basePath: "/system/users",
      },
      {
        item: { path: "roles", meta: { title: "角色管理" } } as unknown as RouteRecordRaw,
        basePath: "/system/roles",
      },
    ];
    const wrapper = mount(MenuFixture, {
      props: { entries },
      global: {
        plugins: [router],
        stubs: globalStubs,
        config: {
          warnHandler: (message) => {
            warnings.push(String(message));
          },
        },
      },
    });

    const paths = ["/system/users", "/system/roles", "/dashboard", "/system/users"];
    for (const path of paths) {
      await router.push(path);
      await flushPromises();
    }

    const links = wrapper.findAll(".app-link-stub");
    await links[1].trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/system/users");

    await wrapper.findAll(".app-link-stub")[2].trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/system/roles");

    await wrapper.findAll(".app-link-stub")[0].trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/dashboard");

    expect(warnings.some((message) => message.includes("Maximum recursive updates exceeded"))).toBe(
      false
    );
    wrapper.unmount();
  });
});
