import { defineComponent, reactive } from "vue";
import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import ProSearch from "@/components/ProSearch/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import ProFormDrawer from "@/components/ProFormDrawer/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import { useUserStoreHook } from "@/store/modules/user-store";
import type { ProTableExpose, ProTableRequestResult } from "@/components/ProTable/types";

const ElFormStub = defineComponent({
  props: {
    model: {
      type: Object,
      default: () => ({}),
    },
  },
  setup(_, { expose }) {
    expose({
      resetFields: () => undefined,
      clearValidate: () => undefined,
      validate: () => true,
    });

    return {};
  },
  template: "<form class='el-form-stub'><slot /></form>",
});

const ElTableStub = defineComponent({
  name: "ElTable",
  props: {
    data: {
      type: Array,
      default: () => [],
    },
  },
  emits: ["selection-change"],
  template: "<div class='ff-table'><slot /></div>",
});

const loadingStates: boolean[] = [];
function recordLoading(_el: HTMLElement, binding: { value?: boolean }) {
  loadingStates.push(Boolean(binding.value));
}

const testGlobal = {
  stubs: {
    "el-form": ElFormStub,
    "el-form-item": {
      template: "<div class='el-form-item-stub'><slot /></div>",
    },
    "el-input": true,
    "el-button": {
      emits: ["click"],
      template: "<button @click=\"$emit('click')\"><slot /></button>",
    },
    "el-table": ElTableStub,
    "el-table-column": {
      template: "<div class='el-table-column-stub'><slot /></div>",
    },
    "el-drawer": {
      props: ["modelValue", "title"],
      emits: ["update:modelValue", "close"],
      template:
        "<section class='el-drawer-stub'><header>{{ title }}</header><div><slot /></div><footer><slot name='footer' /></footer></section>",
    },
    "el-dropdown": {
      template: "<div class='el-dropdown-stub'><slot /><slot name='dropdown' /></div>",
    },
    "el-dropdown-menu": {
      template: "<div class='el-dropdown-menu-stub'><slot /></div>",
    },
    "el-dropdown-item": {
      template: "<div class='el-dropdown-item-stub'><slot /></div>",
    },
  },
  directives: {
    loading: { mounted: recordLoading, updated: recordLoading },
    hasPerm: () => undefined,
  },
};

function setUserPerms(perms: string[]) {
  const userStore = useUserStoreHook();
  userStore.userInfo.roles = [];
  userStore.userInfo.perms = perms;
}

describe("pro components", () => {
  beforeEach(() => {
    setUserPerms([]);
  });

  it("renders ProSearch and emits submit/reset", async () => {
    const wrapper = mount(ProSearch, {
      props: {
        model: {
          keyword: "",
        },
      },
      slots: {
        default: "<el-form-item label='关键字'><el-input /></el-form-item>",
      },
      global: testGlobal,
    });

    expect(wrapper.find(".ff-filter-panel").exists()).toBe(true);
    expect(wrapper.find(".ff-toolbar").exists()).toBe(true);

    const buttons = wrapper.findAll("button");
    await buttons[0]?.trigger("click");
    await buttons[1]?.trigger("click");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    expect(wrapper.emitted("reset")).toHaveLength(1);
  });

  it("renders ProTable and forwards selection/pagination events", async () => {
    const wrapper = mount(ProTable, {
      props: {
        title: "用户数据",
        data: [{ id: 1, name: "admin" }],
        total: 20,
        page: 1,
        limit: 10,
      },
      slots: {
        actions: "<button class='create-btn'>新增</button>",
        default:
          "<el-table-column type='selection' width='50' /><el-table-column label='昵称' prop='name' />",
      },
      global: {
        ...testGlobal,
        stubs: {
          ...testGlobal.stubs,
          Pagination: {
            template:
              "<button class='pagination-trigger' @click=\"$emit('pagination')\">pagination</button>",
          },
        },
      },
    });

    expect(wrapper.find(".ff-data-panel__title").text()).toContain("用户数据");
    expect(wrapper.find(".create-btn").exists()).toBe(true);
    expect(wrapper.find(".ff-table").exists()).toBe(true);

    await wrapper.find(".pagination-trigger").trigger("click");
    expect(wrapper.emitted("pagination")).toHaveLength(1);
  });

  it("renders ProTable without a density toggle and collapses the header without actions", () => {
    const withoutActions = mount(ProTable, {
      props: {
        data: [],
      },
      global: testGlobal,
    });

    expect(withoutActions.find(".ff-data-panel__title").exists()).toBe(false);
    expect(withoutActions.find(".ff-data-panel__header").exists()).toBe(false);
    expect(withoutActions.find(".ff-data-panel__actions").exists()).toBe(false);
    expect(withoutActions.find(".ff-table-density-btn").exists()).toBe(false);

    const withActions = mount(ProTable, {
      props: {
        data: [],
      },
      slots: {
        actions: "<button class='create-btn'>新增</button>",
      },
      global: testGlobal,
    });

    expect(withActions.find(".ff-data-panel__header").exists()).toBe(true);
    expect(withActions.find(".ff-data-panel__actions").exists()).toBe(true);
    expect(withActions.find(".create-btn").exists()).toBe(true);
    expect(withActions.find(".ff-table-density-btn").exists()).toBe(false);
  });

  it("supports request-driven mode and reload", async () => {
    const requestMock = vi.fn().mockResolvedValue({
      list: [{ id: 1, name: "admin" }],
      total: 1,
    });
    const request = requestMock;

    const wrapper = mount(ProTable, {
      props: {
        title: "用户数据",
        request,
        params: {
          keyword: "admin",
        },
      },
      slots: {
        default: "<el-table-column label='昵称' prop='name' />",
      },
      global: {
        ...testGlobal,
        stubs: {
          ...testGlobal.stubs,
          Pagination: {
            template:
              "<button class='pagination-trigger' @click=\"$emit('pagination', { page: 2, limit: 10 })\">pagination</button>",
          },
        },
      },
    });

    await flushPromises();
    expect(requestMock).toHaveBeenCalledWith({
      keyword: "admin",
      pageNum: 1,
      pageSize: 10,
    });
    expect(wrapper.find(".pagination-trigger").exists()).toBe(true);

    await wrapper.find(".pagination-trigger").trigger("click");
    await flushPromises();
    expect(requestMock).toHaveBeenCalledTimes(2);

    await (wrapper.vm as ProTableExpose).reload();
    await flushPromises();
    expect(requestMock).toHaveBeenCalledTimes(3);
  });

  it("merges params change and reload(true) into a single page-one request", async () => {
    const requestMock = vi.fn().mockResolvedValue({ list: [], total: 0 });
    const params = reactive<Record<string, unknown>>({ keyword: "a" });

    const wrapper = mount(ProTable, {
      props: {
        title: "用户数据",
        request: requestMock,
        params,
      },
      global: testGlobal,
    });

    await flushPromises();
    expect(requestMock).toHaveBeenCalledTimes(1);

    params.keyword = "b";
    await (wrapper.vm as ProTableExpose).reload(true);
    await flushPromises();

    expect(requestMock).toHaveBeenCalledTimes(2);
    expect(requestMock).toHaveBeenLastCalledWith({
      keyword: "b",
      pageNum: 1,
      pageSize: 10,
    });
  });

  it("resets to page one when params change on a later page", async () => {
    const requestMock = vi.fn().mockResolvedValue({ list: [], total: 20 });
    const params = reactive<Record<string, unknown>>({ keyword: "a" });

    const wrapper = mount(ProTable, {
      props: {
        title: "用户数据",
        request: requestMock,
        params,
      },
      global: {
        ...testGlobal,
        stubs: {
          ...testGlobal.stubs,
          Pagination: {
            emits: ["update:page", "update:limit", "pagination"],
            template:
              "<button class='pagination-trigger' @click=\"$emit('update:page', 2); $emit('pagination', { page: 2, limit: 10 })\">pagination</button>",
          },
        },
      },
    });

    await flushPromises();
    await wrapper.find(".pagination-trigger").trigger("click");
    await flushPromises();
    expect(requestMock).toHaveBeenLastCalledWith({
      keyword: "a",
      pageNum: 2,
      pageSize: 10,
    });

    params.keyword = "b";
    await flushPromises();
    expect(requestMock).toHaveBeenLastCalledWith({
      keyword: "b",
      pageNum: 1,
      pageSize: 10,
    });
  });

  it("drops a stale response that resolves after a newer request", async () => {
    let resolveFirst: (value: ProTableRequestResult<unknown>) => void = () => undefined;
    let resolveSecond: (value: ProTableRequestResult<unknown>) => void = () => undefined;
    const requestMock = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise<ProTableRequestResult<unknown>>((resolve) => {
            resolveFirst = resolve;
          })
      )
      .mockImplementationOnce(
        () =>
          new Promise<ProTableRequestResult<unknown>>((resolve) => {
            resolveSecond = resolve;
          })
      );

    const wrapper = mount(ProTable, {
      props: {
        title: "用户数据",
        request: requestMock,
        params: { keyword: "a" },
      },
      global: testGlobal,
    });

    await flushPromises();
    const reloadPromise = (wrapper.vm as ProTableExpose).reload();

    resolveSecond({ list: [{ id: 2, name: "new" }], total: 1 });
    await flushPromises();
    resolveFirst({ list: [{ id: 1, name: "stale" }], total: 99 });
    await reloadPromise;
    await flushPromises();

    expect(wrapper.findComponent(ElTableStub).props("data")).toEqual([{ id: 2, name: "new" }]);
  });

  it("does not flash the loading indicator for requests faster than 120ms", async () => {
    loadingStates.length = 0;
    const requestMock = vi.fn().mockResolvedValue({ list: [], total: 0 });

    mount(ProTable, {
      props: {
        title: "用户数据",
        request: requestMock,
        params: { keyword: "a" },
      },
      global: testGlobal,
    });

    await flushPromises();
    expect(requestMock).toHaveBeenCalledTimes(1);
    expect(loadingStates).not.toContain(true);
  });

  it("keeps the loading indicator visible across consecutive slow requests", async () => {
    loadingStates.length = 0;
    let resolveFirst: (value: ProTableRequestResult<unknown>) => void = () => undefined;
    let resolveSecond: (value: ProTableRequestResult<unknown>) => void = () => undefined;
    const requestMock = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise<ProTableRequestResult<unknown>>((resolve) => {
            resolveFirst = resolve;
          })
      )
      .mockImplementationOnce(
        () =>
          new Promise<ProTableRequestResult<unknown>>((resolve) => {
            resolveSecond = resolve;
          })
      );

    const wrapper = mount(ProTable, {
      props: {
        title: "用户数据",
        request: requestMock,
        params: { keyword: "a" },
      },
      global: testGlobal,
    });

    await new Promise((resolve) => setTimeout(resolve, 150));
    expect(loadingStates.at(-1)).toBe(true);

    const secondReload = (wrapper.vm as ProTableExpose).reload();
    expect(loadingStates.at(-1)).toBe(true);

    resolveFirst({ list: [{ id: 1 }], total: 1 });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(loadingStates.at(-1)).toBe(true);

    resolveSecond({ list: [{ id: 2 }], total: 2 });
    await secondReload;
    await flushPromises();
    expect(loadingStates.at(-1)).toBe(false);
  });

  it("renders ManagementToolbar actions and overflow entries", async () => {
    setUserPerms(["system:users:import"]);
    const wrapper = mount(ManagementToolbar, {
      props: {
        model: { keyword: "" },
        overflowPerms: ["system:users:import"],
      },
      slots: {
        default: "<el-form-item label='关键字'><el-input /></el-form-item>",
        actions: "<button class='primary-action'>新增用户</button>",
        "overflow-actions": "<div class='overflow-entry'>导入用户</div>",
      },
      global: testGlobal,
    });

    expect(wrapper.find(".ff-management-toolbar").exists()).toBe(true);
    expect(wrapper.find(".ff-filter-panel").exists()).toBe(true);

    // 搜索/重置紧跟筛选项；页面动作与分隔线位于右对齐组
    const queryActions = wrapper.find(".ff-management-toolbar__query-actions");
    expect(queryActions.exists()).toBe(true);
    expect(queryActions.findAll("button")).toHaveLength(2);
    expect(queryActions.find(".ff-button-soft-primary").exists()).toBe(true);
    expect(queryActions.find(".ff-management-toolbar__reset").classes()).toContain(
      "ff-button-secondary"
    );

    const trailingActions = wrapper.find(".ff-toolbar__actions");
    expect(trailingActions.exists()).toBe(true);
    expect(trailingActions.find(".primary-action").exists()).toBe(true);
    expect(trailingActions.find(".ff-management-toolbar__divider").exists()).toBe(true);
    expect(wrapper.find(".overflow-entry").exists()).toBe(true);

    const buttons = wrapper.findAll("button");
    await buttons[0]?.trigger("click");
    await buttons[1]?.trigger("click");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    expect(wrapper.emitted("reset")).toHaveLength(1);
  });

  it("keeps search/reset next to filters when there are no page actions", async () => {
    setUserPerms([]);
    const wrapper = mount(ManagementToolbar, {
      props: {
        model: { keyword: "" },
      },
      slots: {
        default: "<el-form-item label='关键字'><el-input /></el-form-item>",
      },
      global: testGlobal,
    });

    expect(wrapper.find(".ff-management-toolbar__query-actions").exists()).toBe(true);
    expect(wrapper.find(".ff-toolbar__actions").exists()).toBe(false);
    expect(wrapper.find(".ff-management-toolbar__divider").exists()).toBe(false);

    const buttons = wrapper.findAll("button");
    await buttons[0]?.trigger("click");
    await buttons[1]?.trigger("click");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    expect(wrapper.emitted("reset")).toHaveLength(1);
  });

  it("hides the overflow trigger when no overflow permission matches", () => {
    setUserPerms(["system:users:query"]);
    const wrapper = mount(ManagementToolbar, {
      props: {
        model: { keyword: "" },
        overflowPerms: ["system:users:import", "system:users:delete"],
      },
      slots: {
        "overflow-actions": "<div class='overflow-entry'>导入用户</div>",
      },
      global: testGlobal,
    });

    expect(wrapper.find(".ff-management-toolbar__overflow").exists()).toBe(false);
    expect(wrapper.find(".overflow-entry").exists()).toBe(false);
  });

  it("honors wildcard overflow permissions", () => {
    setUserPerms([]);
    const wrapper = mount(ManagementToolbar, {
      props: {
        model: { keyword: "" },
      },
      slots: {
        "overflow-actions": "<div class='overflow-entry'>导入用户</div>",
      },
      global: testGlobal,
    });

    expect(wrapper.find(".ff-management-toolbar__overflow").exists()).toBe(true);
  });

  it("renders ProFormDrawer and emits submit/cancel", async () => {
    const wrapper = mount(ProFormDrawer, {
      props: {
        modelValue: true,
        title: "新增用户",
        model: {
          username: "",
        },
      },
      slots: {
        default: "<el-form-item label='用户名'><el-input /></el-form-item>",
      },
      global: testGlobal,
    });

    expect(wrapper.find(".el-drawer-stub").exists()).toBe(true);

    const buttons = wrapper.findAll("button");
    await buttons[0]?.trigger("click");
    await buttons[1]?.trigger("click");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    expect(wrapper.emitted("cancel")).toHaveLength(1);
  });
});
