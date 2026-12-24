import { mount } from "@vue/test-utils";
import ElementPlus from "element-plus";
import { createPinia, setActivePinia } from "pinia";
import { defineComponent, h } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";
import AppIcon from "@/components/AppIcon/index.vue";
import UserPage from "../index.vue";

vi.mock("@/api/system/user-api", () => ({
  default: {
    deleteByIds: vi.fn(),
    export: vi.fn(),
    getPage: vi.fn().mockResolvedValue({ list: [], total: 0 }),
    retryBatchDelete: vi.fn(),
  },
}));

vi.mock("@/api/system/dept-api", () => ({
  default: {
    getList: vi.fn().mockResolvedValue([]),
  },
}));

vi.mock("@/plugins/realtime", () => ({
  cleanupRealtimeConnections: vi.fn(),
}));

const ProTableStub = defineComponent({
  name: "ProTable",
  setup(_props, { expose }) {
    expose({ reload: vi.fn() });
    return () => h("div", { class: "pro-table-stub" });
  },
});

const stubs = {
  BatchDeleteResultDialog: true,
  ColumnSelector: true,
  DeptTree: true,
  ProTable: ProTableStub,
  UserFormDrawer: true,
  UserImport: true,
  UserResetPasswordDialog: true,
};

function mountUserPage() {
  return mount(UserPage, {
    attachTo: document.body,
    global: {
      components: { AppIcon },
      directives: { hasPerm: () => undefined },
      plugins: [ElementPlus],
      stubs,
    },
  });
}

function findStatusSelect(wrapper: ReturnType<typeof mountUserPage>) {
  const selects = wrapper.findAllComponents({ name: "ElSelect" });
  const statusSelect = selects.find((select) => select.props("placeholder") === "状态");

  expect(statusSelect).toBeDefined();
  return statusSelect!;
}

describe("用户管理筛选工具栏前缀", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    sessionStorage.clear();
  });

  it("未选择状态时不渲染前缀", () => {
    const wrapper = mountUserPage();

    expect(findStatusSelect(wrapper).find(".ff-management-toolbar__filter-prefix").exists()).toBe(
      false
    );

    wrapper.unmount();
  });

  it("选中禁用（0）时显示状态前缀", async () => {
    const wrapper = mountUserPage();
    const statusSelect = findStatusSelect(wrapper);

    await statusSelect.setValue(0);

    expect(statusSelect.find(".ff-management-toolbar__filter-prefix").text()).toBe("状态");
    wrapper.unmount();
  });

  it("清空与点击重置后前缀彻底移除", async () => {
    const wrapper = mountUserPage();
    const statusSelect = findStatusSelect(wrapper);
    await statusSelect.setValue(0);
    expect(statusSelect.find(".ff-management-toolbar__filter-prefix").exists()).toBe(true);

    await statusSelect.setValue(undefined);
    expect(statusSelect.find(".ff-management-toolbar__filter-prefix").exists()).toBe(false);

    await statusSelect.setValue(0);
    expect(statusSelect.find(".ff-management-toolbar__filter-prefix").exists()).toBe(true);

    await wrapper.get(".ff-management-toolbar__reset").trigger("click");
    await wrapper.vm.$nextTick();

    expect(wrapper.find(".ff-management-toolbar__filter-prefix").exists()).toBe(false);
    wrapper.unmount();
  });
});
