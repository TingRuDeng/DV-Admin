import { defineComponent, nextTick, reactive } from "vue";
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ProSearch from "@/components/ProSearch/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import ProFormDrawer from "@/components/ProFormDrawer/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import { hasActiveFilterValues } from "@/components/ManagementToolbar/filter-state";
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
      props: {
        disabled: {
          type: Boolean,
          default: false,
        },
      },
      emits: ["click"],
      template: "<button :disabled='disabled' @click=\"$emit('click')\"><slot /></button>",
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
        model: { keyword: "admin" },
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

    // 查询动作区仅保留重置；页面动作与分隔线位于右对齐组
    const queryActions = wrapper.find(".ff-management-toolbar__query-actions");
    expect(queryActions.exists()).toBe(true);
    expect(queryActions.findAll("button")).toHaveLength(1);
    expect(queryActions.find(".ff-button-soft-primary").exists()).toBe(false);
    expect(queryActions.text()).not.toContain("搜索");
    expect(queryActions.find(".ff-management-toolbar__reset").classes()).toContain(
      "ff-button-secondary"
    );

    const trailingActions = wrapper.find(".ff-toolbar__actions");
    expect(trailingActions.exists()).toBe(true);
    expect(trailingActions.find(".primary-action").exists()).toBe(true);
    expect(trailingActions.find(".ff-management-toolbar__divider").exists()).toBe(true);
    expect(wrapper.find(".overflow-entry").exists()).toBe(true);

    const resetButton = queryActions.find("button");
    expect(resetButton.attributes("disabled")).toBeUndefined();
    await resetButton.trigger("click");
    wrapper.findComponent(ProSearch).vm.$emit("submit");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    expect(wrapper.emitted("reset")).toHaveLength(1);
  });

  it("keeps reset next to filters when there are no page actions", async () => {
    setUserPerms([]);
    const wrapper = mount(ManagementToolbar, {
      props: {
        model: { keyword: "admin" },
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
    expect(buttons).toHaveLength(1);
    expect(buttons[0].text()).toContain("重置");
    await buttons[0].trigger("click");
    wrapper.findComponent(ProSearch).vm.$emit("submit");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    expect(wrapper.emitted("reset")).toHaveLength(1);
  });

  it("disables reset for empty filter values and enables for 0/false/nested values", async () => {
    const model = reactive<Record<string, unknown>>({
      keyword: "",
      count: undefined,
      nested: { flag: undefined as boolean | undefined, items: [] as string[] },
    });
    const nested = model.nested as { flag?: boolean; items: string[] };
    const wrapper = mount(ManagementToolbar, {
      props: { model },
      slots: {
        default: "<el-form-item label='关键字'><el-input /></el-form-item>",
      },
      global: testGlobal,
    });
    const resetButton = () => wrapper.find(".ff-management-toolbar__reset");

    expect(resetButton().attributes("disabled")).toBeDefined();
    await resetButton().trigger("click");
    expect(wrapper.emitted("reset")).toBeUndefined();

    model.keyword = "  ";
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeDefined();

    model.keyword = "admin";
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeUndefined();
    await resetButton().trigger("click");
    expect(wrapper.emitted("reset")).toHaveLength(1);

    model.keyword = "";
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeDefined();

    model.count = 0;
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeUndefined();
    model.count = undefined;
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeDefined();

    nested.flag = false;
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeUndefined();
    nested.flag = undefined;
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeDefined();

    nested.items = ["有效项"];
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeUndefined();
    nested.items = ["", "   "];
    await nextTick();
    expect(resetButton().attributes("disabled")).toBeDefined();
  });

  it("honors explicit resetDisabled override", async () => {
    const disabledWrapper = mount(ManagementToolbar, {
      props: { model: { keyword: "admin" }, resetDisabled: true },
      global: testGlobal,
    });
    const disabledButton = disabledWrapper.find(".ff-management-toolbar__reset");
    expect(disabledButton.attributes("disabled")).toBeDefined();
    await disabledButton.trigger("click");
    expect(disabledWrapper.emitted("reset")).toBeUndefined();

    const enabledWrapper = mount(ManagementToolbar, {
      props: { model: { keyword: "" }, resetDisabled: false },
      global: testGlobal,
    });
    const enabledButton = enabledWrapper.find(".ff-management-toolbar__reset");
    expect(enabledButton.attributes("disabled")).toBeUndefined();
    await enabledButton.trigger("click");
    expect(enabledWrapper.emitted("reset")).toHaveLength(1);
  });

  it("ignores specified keys and evaluates nested filter values", () => {
    expect(hasActiveFilterValues({ pageGroup: "FIXED_ASSET" }, ["pageGroup"])).toBe(false);
    expect(hasActiveFilterValues({ pageGroup: "FIXED_ASSET", search: "x" }, ["pageGroup"])).toBe(
      true
    );
    expect(hasActiveFilterValues({ status: 0 })).toBe(true);
    expect(hasActiveFilterValues({ isActive: false })).toBe(true);
    expect(hasActiveFilterValues({ range: ["", " "], nested: { empty: [] } })).toBe(false);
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

describe("ProTable auto reload debounce", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  });

  afterEach(() => {
    vi.useRealTimers();
    document.body.innerHTML = "";
  });

  function mountHost(
    request: (params: Record<string, unknown>) => Promise<ProTableRequestResult<unknown>>
  ) {
    const params = reactive<Record<string, unknown>>({ keyword: "", status: "" });
    const Host = defineComponent({
      components: { ProTable },
      setup() {
        return { params, request };
      },
      template: `
        <div>
          <input class="keyword-input" v-model="params.keyword" />
          <button class="set-keyword" type="button" @click="params.keyword = '中文'">set</button>
          <div class="el-select">
            <input class="select-input" v-model="params.status" />
          </div>
          <ProTable :request="request" :params="params" />
        </div>
      `,
    });
    return mount(Host, { attachTo: document.body, global: testGlobal });
  }

  async function mountReadyHost() {
    const requestMock = vi.fn().mockResolvedValue({ list: [], total: 0 });
    const wrapper = mountHost(requestMock);
    await flushPromises();
    requestMock.mockClear();
    return { wrapper, requestMock };
  }

  it("debounces consecutive text input events to one latest request after 280ms", async () => {
    const { wrapper, requestMock } = await mountReadyHost();
    try {
      const input = wrapper.find("input.keyword-input");
      await input.setValue("a");
      await input.setValue("ab");
      await input.setValue("abc");

      expect(requestMock).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(279);
      expect(requestMock).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      await flushPromises();

      expect(requestMock).toHaveBeenCalledTimes(1);
      expect(requestMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ keyword: "abc", pageNum: 1, pageSize: 10 })
      );
    } finally {
      wrapper.unmount();
    }
  });

  it("defers IME composition input until compositionend then debounces once", async () => {
    const { wrapper, requestMock } = await mountReadyHost();
    try {
      const input = wrapper.find("input.keyword-input");
      await input.trigger("compositionstart");
      await input.setValue("中");
      await input.setValue("中文");
      expect(requestMock).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(1000);
      await flushPromises();
      expect(requestMock).not.toHaveBeenCalled();

      await input.trigger("compositionend");
      await input.setValue("中文");
      await vi.advanceTimersByTimeAsync(279);
      expect(requestMock).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      await flushPromises();

      expect(requestMock).toHaveBeenCalledTimes(1);
      expect(requestMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ keyword: "中文", pageNum: 1, pageSize: 10 })
      );
    } finally {
      wrapper.unmount();
    }
  });

  it("sends immediately on explicit reload and cancels the pending debounce timer", async () => {
    const { wrapper, requestMock } = await mountReadyHost();
    try {
      const input = wrapper.find("input.keyword-input");
      await input.setValue("abc");

      const table = wrapper.findComponent(ProTable);
      await (table.vm as ProTableExpose).reload(true);
      await flushPromises();
      expect(requestMock).toHaveBeenCalledTimes(1);
      expect(requestMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ keyword: "abc", pageNum: 1, pageSize: 10 })
      );

      await vi.advanceTimersByTimeAsync(280);
      await flushPromises();
      expect(requestMock).toHaveBeenCalledTimes(1);
    } finally {
      wrapper.unmount();
    }
  });

  it("refreshes immediately for inputs outside text filters and cancels in-flight debounce", async () => {
    const { wrapper, requestMock } = await mountReadyHost();
    try {
      await wrapper.find("input.keyword-input").setValue("abc");
      // .el-select 内的输入按非文本筛选处理：立即刷新并取消文本防抖。
      await wrapper.find("input.select-input").setValue("ACTIVE");
      await flushPromises();

      expect(requestMock).toHaveBeenCalledTimes(1);
      expect(requestMock).toHaveBeenLastCalledWith(
        expect.objectContaining({
          keyword: "abc",
          status: "ACTIVE",
          pageNum: 1,
          pageSize: 10,
        })
      );

      await vi.advanceTimersByTimeAsync(280);
      await flushPromises();
      expect(requestMock).toHaveBeenCalledTimes(1);
    } finally {
      wrapper.unmount();
    }
  });

  it("cancels pending text debounce on unmount and sends no late request", async () => {
    const { wrapper, requestMock } = await mountReadyHost();
    await wrapper.find("input.keyword-input").setValue("abc");
    expect(requestMock).not.toHaveBeenCalled();

    wrapper.unmount();
    await vi.advanceTimersByTimeAsync(1000);
    await flushPromises();
    expect(requestMock).not.toHaveBeenCalled();
  });

  it("isolates IME composition per target and cleans up after one instance unmounts", async () => {
    const first = await mountReadyHost();
    const second = await mountReadyHost();
    let firstUnmounted = false;
    try {
      await first.wrapper.find("input.keyword-input").trigger("compositionstart");
      first.wrapper.unmount();
      firstUnmounted = true;

      const secondInput = second.wrapper.find("input.keyword-input");
      await secondInput.setValue("中文");
      expect(second.requestMock).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(279);
      expect(second.requestMock).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      await flushPromises();

      expect(second.requestMock).toHaveBeenCalledTimes(1);
      expect(second.requestMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ keyword: "中文", pageNum: 1, pageSize: 10 })
      );
    } finally {
      if (!firstUnmounted) {
        first.wrapper.unmount();
      }
      second.wrapper.unmount();
    }
  });

  it("does not clear another active IME composition when one composition ends", async () => {
    const first = await mountReadyHost();
    const second = await mountReadyHost();
    try {
      const firstInput = first.wrapper.find("input.keyword-input");
      const secondInput = second.wrapper.find("input.keyword-input");
      await firstInput.trigger("compositionstart");
      await secondInput.trigger("compositionstart");
      await firstInput.trigger("compositionend");

      // 第二个实例仍在组合态：参数变更应暂缓，而不是被第一个实例结束误放行。
      (secondInput.element as HTMLInputElement).value = "中文";
      await second.wrapper.find("button.set-keyword").trigger("click");
      await vi.advanceTimersByTimeAsync(1000);
      await flushPromises();
      expect(second.requestMock).not.toHaveBeenCalled();

      await secondInput.trigger("compositionend");
      await vi.advanceTimersByTimeAsync(280);
      await flushPromises();
      expect(second.requestMock).toHaveBeenCalledTimes(1);
      expect(second.requestMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ keyword: "中文", pageNum: 1, pageSize: 10 })
      );
    } finally {
      first.wrapper.unmount();
      second.wrapper.unmount();
    }
  });
});
