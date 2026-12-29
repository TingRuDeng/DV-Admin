import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick } from "vue";

const mocks = vi.hoisted(() => ({
  getFormData: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  roleOptions: vi.fn(),
  deptOptions: vi.fn(),
  roleFormData: vi.fn(),
}));

vi.mock("@/api/system/user-api", () => ({
  default: {
    getFormData: mocks.getFormData,
    create: mocks.create,
    update: mocks.update,
  },
}));

vi.mock("@/api/system/role-api", () => ({
  default: {
    getOptions: mocks.roleOptions,
    getFormData: mocks.roleFormData,
    create: mocks.create,
    update: mocks.update,
  },
}));

vi.mock("@/api/system/dept-api", () => ({
  default: { getOptions: mocks.deptOptions },
}));

vi.mock("@/store/modules/app-store", () => ({
  useAppStore: () => ({ device: "desktop" }),
}));

import UserFormDrawer from "../user/components/UserFormDrawer.vue";
import RoleFormDrawer from "../role/components/RoleFormDrawer.vue";

const ProFormDrawerStub = defineComponent({
  name: "ProFormDrawer",
  props: {
    modelValue: { type: Boolean, default: false },
    title: { type: String, default: "" },
    loading: { type: Boolean, default: false },
    model: { type: Object, default: () => ({}) },
    rules: { type: Object, default: () => ({}) },
  },
  emits: ["update:modelValue", "submit", "close", "cancel"],
  setup(_props, { expose }) {
    expose({
      validate: (callback: (valid: boolean) => void) => callback(true),
      resetFields: () => undefined,
      clearValidate: () => undefined,
    });
    return {};
  },
  template: "<div class='pro-form-drawer-stub'><slot /></div>",
});

const stubs = {
  ProFormDrawer: ProFormDrawerStub,
  "el-form-item": { template: "<div class='el-form-item-stub'><slot /></div>" },
  "el-input": true,
  "el-tree-select": true,
  "el-select": { template: "<div><slot /></div>" },
  "el-option": true,
  "el-switch": true,
  "el-radio-group": { template: "<div><slot /></div>" },
  "el-radio": true,
  "el-input-number": true,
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

function drawerState(wrapper: ReturnType<typeof mount>) {
  const drawer = wrapper.findComponent(ProFormDrawerStub);
  return {
    drawer,
    title: () => drawer.props("title") as string,
    loading: () => drawer.props("loading") as boolean,
    model: () => drawer.props("model") as Record<string, unknown>,
  };
}

describe("form drawers in-flight race handling", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.roleOptions.mockResolvedValue([{ id: "r1", label: "管理员" }]);
    mocks.deptOptions.mockResolvedValue([{ id: "d1", label: "总部" }]);
    (globalThis as Record<string, unknown>).ElMessage = {
      success: vi.fn(),
      error: vi.fn(),
      warning: vi.fn(),
    };
  });

  it("UserFormDrawer discards stale edit when switching to create", async () => {
    const pendingOptions = deferred<Array<Record<string, unknown>>>();
    mocks.roleOptions.mockReturnValueOnce(pendingOptions.promise);
    mocks.getFormData.mockResolvedValue({ id: "u1", username: "stale-user" });
    const wrapper = mount(UserFormDrawer, { global: { stubs } });
    const state = drawerState(wrapper);
    const vm = wrapper.vm as unknown as {
      openEdit: (id: string) => Promise<void>;
      openCreate: () => Promise<void>;
    };

    const editPromise = vm.openEdit("u1");
    await nextTick();
    expect(state.loading()).toBe(true);

    const createPromise = vm.openCreate();
    pendingOptions.resolve([{ id: "r1", label: "管理员" }]);
    await Promise.all([editPromise, createPromise]);
    await flushPromises();

    expect(mocks.getFormData).not.toHaveBeenCalled();
    expect(state.title()).toBe("新增用户");
    expect(state.model().username).toBeUndefined();
    expect(state.loading()).toBe(false);
  });

  it("UserFormDrawer ignores late edit response after close", async () => {
    const pendingForm = deferred<Record<string, unknown>>();
    mocks.getFormData.mockReturnValueOnce(pendingForm.promise);
    const wrapper = mount(UserFormDrawer, { global: { stubs } });
    const state = drawerState(wrapper);
    const vm = wrapper.vm as unknown as { openEdit: (id: string) => Promise<void> };

    const editPromise = vm.openEdit("u2");
    await flushPromises();
    expect(state.loading()).toBe(true);

    await state.drawer.vm.$emit("close");
    await nextTick();
    expect(state.loading()).toBe(false);

    pendingForm.resolve({ id: "u2", username: "late-user" });
    await editPromise;
    await flushPromises();

    expect(state.model().username).toBeUndefined();
    expect(state.drawer.props("modelValue")).toBe(false);
  });

  it("RoleFormDrawer discards stale edit and resets loading on failure", async () => {
    const pendingForm = deferred<Record<string, unknown>>();
    mocks.roleOptions.mockResolvedValue([{ id: "r1", label: "管理员" }]);
    mocks.deptOptions.mockResolvedValue([{ id: "d1", label: "总部" }]);
    mocks.roleFormData.mockReturnValueOnce(pendingForm.promise);
    const wrapper = mount(RoleFormDrawer, { global: { stubs } });
    const state = drawerState(wrapper);
    const vm = wrapper.vm as unknown as {
      openEdit: (id: string) => Promise<void>;
      openCreate: () => Promise<void>;
    };

    const editPromise = vm.openEdit("r1");
    await flushPromises();
    expect(state.loading()).toBe(true);

    const createPromise = vm.openCreate();
    await flushPromises();
    pendingForm.resolve({ id: "r1", name: "stale-role" });
    await Promise.all([editPromise, createPromise]);
    await flushPromises();

    expect(state.title()).toBe("新增角色");
    expect(state.model().name).toBeUndefined();
    expect(state.loading()).toBe(false);
  });

  it("UserFormDrawer refreshes the list but keeps a reopened drawer when an older submit resolves late", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      const pendingCreate = deferred<Record<string, unknown> | undefined>();
      mocks.create.mockReturnValueOnce(pendingCreate.promise);
      const wrapper = mount(UserFormDrawer, { global: { stubs } });
      const state = drawerState(wrapper);
      const vm = wrapper.vm as unknown as { openCreate: () => Promise<void> };

      await vm.openCreate();
      await flushPromises();

      await state.drawer.vm.$emit("submit");
      await vi.advanceTimersByTimeAsync(300);
      expect(mocks.create).toHaveBeenCalledTimes(1);

      // A 提交挂起期间用户关闭抽屉并重新打开新增 B，且已录入草稿内容
      await state.drawer.vm.$emit("close");
      await vm.openCreate();
      await flushPromises();
      state.model().username = "draft-b";
      expect(state.title()).toBe("新增用户");

      pendingCreate.resolve(undefined);
      await flushPromises();

      // 列表刷新照常，但不得关闭或清空新打开的 B 抽屉
      expect(wrapper.emitted("success")).toHaveLength(1);
      expect(state.drawer.props("modelValue")).toBe(true);
      expect(state.title()).toBe("新增用户");
      expect(state.model().username).toBe("draft-b");
      expect(state.loading()).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });
});
