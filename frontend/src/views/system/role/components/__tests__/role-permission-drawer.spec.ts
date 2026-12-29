import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick } from "vue";

const mocks = vi.hoisted(() => ({
  getOptions: vi.fn(),
  getRoleMenuIds: vi.fn(),
  updateRoleMenus: vi.fn(),
}));

vi.mock("@/api/system/menu-api", () => ({
  default: { getOptions: mocks.getOptions },
}));

vi.mock("@/api/system/role-api", () => ({
  default: {
    getRoleMenuIds: mocks.getRoleMenuIds,
    updateRoleMenus: mocks.updateRoleMenus,
  },
}));

vi.mock("@/store/modules/app-store", () => ({
  useAppStore: () => ({ device: "desktop" }),
}));

import RolePermissionDrawer from "../RolePermissionDrawer.vue";

const treeState = {
  checked: new Set<string | number>(),
  setCheckedCalls: [] as Array<[unknown, boolean, boolean | undefined]>,
  setCheckedKeysCalls: [] as Array<Array<string | number>>,
  filterCalls: [] as string[],
};

function resetTreeState() {
  treeState.checked = new Set();
  treeState.setCheckedCalls = [];
  treeState.setCheckedKeysCalls = [];
  treeState.filterCalls = [];
}

const ProDrawerStub = defineComponent({
  name: "ProDrawer",
  props: {
    modelValue: { type: Boolean, default: false },
    title: { type: String, default: "" },
    size: { type: [String, Number], default: "" },
    loading: { type: Boolean, default: false },
  },
  emits: ["update:modelValue", "submit", "cancel", "close"],
  template:
    "<div class='pro-drawer-stub' :data-loading='String(Boolean(loading))'><slot /><slot name='footer' /></div>",
});

const ElInputStub = defineComponent({
  name: "ElInput",
  props: {
    modelValue: { type: String, default: "" },
    placeholder: { type: String, default: "" },
    clearable: { type: Boolean, default: false },
  },
  emits: ["update:modelValue"],
  template:
    "<input class='el-input-stub' :value='modelValue' @input=\"$emit('update:modelValue', $event.target.value)\" />",
});

const ElButtonStub = defineComponent({
  name: "ElButton",
  emits: ["click"],
  template:
    "<button class='el-button-stub' @click=\"$emit('click')\"><slot name='icon' /><slot /></button>",
});

const ElCheckboxStub = defineComponent({
  name: "ElCheckbox",
  props: { modelValue: { type: Boolean, default: true } },
  emits: ["update:modelValue", "change"],
  template:
    "<label class='el-checkbox-stub'><input type='checkbox' :checked='modelValue' @change=\"$emit('update:modelValue', $event.target.checked); $emit('change', $event.target.checked)\" /><slot /></label>",
});

const ElTooltipStub = defineComponent({
  name: "ElTooltip",
  template: "<div class='el-tooltip-stub'><slot /><slot name='content' /></div>",
});

const ElTreeStub = defineComponent({
  name: "ElTree",
  props: {
    data: { type: Array, default: () => [] },
    nodeKey: { type: String, default: "" },
    checkStrictly: { type: Boolean, default: false },
  },
  emits: ["check", "check-change"],
  setup(_props, { expose, emit }) {
    expose({
      setChecked(key: string | number, checked: boolean, deep?: boolean) {
        treeState.setCheckedCalls.push([key, checked, deep]);
        if (checked) {
          treeState.checked.add(key);
        } else {
          treeState.checked.delete(key);
        }
        emit("check-change");
      },
      setCheckedKeys(keys: Array<string | number>) {
        treeState.setCheckedKeysCalls.push([...keys]);
        treeState.checked = new Set(keys);
        emit("check-change");
      },
      getCheckedKeys() {
        return [...treeState.checked];
      },
      getCheckedNodes() {
        return [...treeState.checked].map((id) => ({ id }));
      },
      filter(value: string) {
        treeState.filterCalls.push(value);
      },
    });
    return {};
  },
  template: "<div class='el-tree-stub' />",
});

const stubs = {
  ProDrawer: ProDrawerStub,
  AppIcon: true,
  "el-input": ElInputStub,
  "el-button": ElButtonStub,
  "el-checkbox": ElCheckboxStub,
  "el-tooltip": ElTooltipStub,
  "el-tree": ElTreeStub,
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

const messageSuccess = vi.fn();

describe("RolePermissionDrawer", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    resetTreeState();
    (globalThis as Record<string, unknown>).ElMessage = { success: messageSuccess };
    mocks.updateRoleMenus.mockResolvedValue(undefined);
  });

  it("resets state on open, drops stale loads, and closes loading on close", async () => {
    const pendingOptions = deferred<Array<Record<string, unknown>>>();
    mocks.getOptions.mockReturnValueOnce(pendingOptions.promise);
    const wrapper = mount(RolePermissionDrawer, { global: { stubs } });
    await wrapper.find(".el-input-stub").setValue("旧关键字");
    await wrapper.find("input[type='checkbox']").setValue(false);

    const openPromise = (
      wrapper.vm as unknown as { open: (row: { id: string; name: string }) => Promise<void> }
    ).open({ id: "role-1", name: "角色一" });
    await nextTick();

    expect(wrapper.findComponent(ProDrawerStub).props("loading")).toBe(true);
    expect((wrapper.find(".el-input-stub").element as HTMLInputElement).value).toBe("");
    expect(treeState.setCheckedKeysCalls[0]).toEqual([]);
    expect(wrapper.findComponent(ProDrawerStub).vm.$slots.footer).toBeUndefined();

    await wrapper.findComponent(ProDrawerStub).vm.$emit("update:modelValue", false);
    await nextTick();
    expect(wrapper.findComponent(ProDrawerStub).props("loading")).toBe(false);

    pendingOptions.resolve([{ id: 1, label: "菜单" }]);
    await openPromise;
    await flushPromises();

    expect(mocks.getRoleMenuIds).not.toHaveBeenCalled();
    expect(wrapper.findComponent(ProDrawerStub).props("loading")).toBe(false);
  });

  it("echoes only leaf ids when parent-child linking is on and guards duplicate submit", async () => {
    const pendingRoleIds = deferred<number[]>();
    mocks.getOptions.mockResolvedValue([
      { id: 1, label: "目录", children: [{ id: 2, label: "菜单" }] },
      { id: 3, label: "按钮" },
    ]);
    mocks.getRoleMenuIds.mockReturnValue(pendingRoleIds.promise);
    const wrapper = mount(RolePermissionDrawer, { global: { stubs } });

    const openPromise = (
      wrapper.vm as unknown as { open: (row: { id: string; name: string }) => Promise<void> }
    ).open({ id: "role-2", name: "角色二" });
    await flushPromises();
    expect(wrapper.findComponent(ProDrawerStub).props("loading")).toBe(true);

    await wrapper.findComponent(ProDrawerStub).vm.$emit("submit");
    await flushPromises();
    expect(mocks.updateRoleMenus).not.toHaveBeenCalled();

    pendingRoleIds.resolve([1, 2, 3]);
    await openPromise;
    await flushPromises();

    expect(wrapper.findComponent(ProDrawerStub).props("loading")).toBe(false);
    expect(treeState.setCheckedCalls.map(([key]) => key)).toEqual([2, 3]);

    await wrapper.findComponent(ProDrawerStub).vm.$emit("submit");
    await flushPromises();
    expect(mocks.updateRoleMenus).toHaveBeenCalledWith("role-2", [2, 3]);
  });

  it("drives select-all from reactive checked count and toggles all ids", async () => {
    mocks.getOptions.mockResolvedValue([
      { id: 1, label: "菜单一" },
      { id: 2, label: "菜单二" },
    ]);
    mocks.getRoleMenuIds.mockResolvedValue([1]);
    const wrapper = mount(RolePermissionDrawer, { global: { stubs } });

    await (
      wrapper.vm as unknown as { open: (row: { id: string; name: string }) => Promise<void> }
    ).open({ id: "role-3", name: "角色三" });
    await flushPromises();
    await nextTick();

    const selectAllButton = () =>
      wrapper.findAll(".el-button-stub").find((button) => button.text().includes("全选"));
    expect(selectAllButton()?.text()).toBe("全选");

    await selectAllButton()?.trigger("click");
    await nextTick();
    await flushPromises();
    expect(treeState.setCheckedKeysCalls.at(-1)).toEqual([1, 2]);
    expect(
      wrapper.findAll(".el-button-stub").some((button) => button.text().includes("取消全选"))
    ).toBe(true);

    await wrapper
      .findAll(".el-button-stub")
      .find((button) => button.text().includes("取消全选"))
      ?.trigger("click");
    await nextTick();
    await flushPromises();
    expect(treeState.setCheckedKeysCalls.at(-1)).toEqual([]);
    expect(
      wrapper.findAll(".el-button-stub").some((button) => button.text().includes("全选"))
    ).toBe(true);
  });
});
