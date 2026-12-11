import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import { ElOption, ElSelect } from "element-plus";
import type { UserOption } from "@/api/system/user-api";
import NoticeFormDrawer from "../NoticeFormDrawer.vue";

const { getOptions, getFormData, updateNotice } = vi.hoisted(() => ({
  getOptions: vi.fn(),
  getFormData: vi.fn(),
  updateNotice: vi.fn(),
}));

vi.mock("@/api/system/user-api", () => ({
  default: { getOptions },
}));

vi.mock("@/api/system/notice-api", () => ({
  default: {
    getFormData,
    create: vi.fn(),
    update: updateNotice,
  },
}));

const ProFormDrawerStub = defineComponent({
  name: "ProFormDrawer",
  props: {
    modelValue: Boolean,
    title: String,
    model: Object,
    rules: Object,
    loading: Boolean,
    size: [String, Number],
    labelWidth: [String, Number],
  },
  emits: ["update:modelValue", "close", "submit", "cancel"],
  setup(_props, { slots, expose }) {
    expose({
      resetFields: () => undefined,
      clearValidate: () => undefined,
      validate: (callback?: (valid: boolean) => void) => callback?.(true),
    });
    return () => h("div", { class: "pro-form-drawer-stub" }, slots.default?.());
  },
});

const ElSelectStub = defineComponent({
  name: "ElSelect",
  props: {
    modelValue: { type: [Array, String], default: undefined },
    multiple: Boolean,
    filterable: Boolean,
    filterMethod: Function,
    placeholder: String,
  },
  emits: ["visible-change", "update:modelValue"],
  template: `<div class="el-select-stub"><slot /></div>`,
});

const ElOptionStub = defineComponent({
  name: "ElOption",
  props: {
    label: String,
    value: [String, Number],
  },
  template: `<span class="el-option-stub" />`,
});

const ElFormItemStub = defineComponent({
  name: "ElFormItem",
  props: { label: String, prop: String },
  template: `<div><slot /></div>`,
});

const ElRadioGroupStub = defineComponent({
  name: "ElRadioGroup",
  props: { modelValue: { type: [String, Number], default: undefined } },
  emits: ["update:modelValue"],
  template: `<div class="el-radio-group-stub"><slot /></div>`,
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function mountDrawer({ realSelect = false } = {}) {
  const stubs = {
    ProFormDrawer: ProFormDrawerStub,
    "el-form-item": ElFormItemStub,
    "el-input": true,
    "el-radio-group": ElRadioGroupStub,
    "el-radio": true,
    WangEditor: true,
    ...(realSelect ? {} : { "el-select": ElSelectStub, "el-option": ElOptionStub }),
  };
  return mount(NoticeFormDrawer, {
    global: {
      stubs,
      components: realSelect ? { ElSelect, ElOption } : {},
    },
  });
}

type DrawerWrapper = ReturnType<typeof mountDrawer>;

function userSelect(wrapper: DrawerWrapper) {
  const select = wrapper
    .findAllComponents(ElSelectStub)
    .find((item) => item.props("placeholder") === "请选择指定用户");
  if (!select) {
    throw new Error("未找到指定用户下拉框");
  }
  return select;
}

function realUserSelect(wrapper: DrawerWrapper) {
  const select = wrapper
    .findAllComponents(ElSelect)
    .find((item) => item.props("placeholder") === "请选择指定用户");
  if (!select) {
    throw new Error("未找到真实指定用户下拉框");
  }
  return select;
}

function optionLabels(select: ReturnType<typeof userSelect>) {
  return select.findAllComponents(ElOptionStub).map((option) => option.props("label"));
}

function renderedDropdownTexts() {
  return Array.from(document.body.querySelectorAll(".el-select-dropdown__item")).map(
    (item) => item.textContent?.trim() ?? ""
  );
}

const pinyinNames: Record<number, string> = {
  17: "zhangsan",
  18: "lisi",
};
const pinyinInitials: Record<number, string> = {
  17: "zs",
  18: "ls",
};

function userOption(id: number, label: string, username: string): UserOption {
  return {
    id,
    value: id,
    label,
    username,
    namePinyin: pinyinNames[id] ?? "",
    namePinyinInitials: pinyinInitials[id] ?? "",
  };
}

describe("NoticeFormDrawer user selector", () => {
  beforeEach(() => {
    getOptions.mockReset();
    getFormData.mockReset();
    updateNotice.mockReset();
    vi.stubGlobal("ElMessage", { success: vi.fn(), error: vi.fn(), warning: vi.fn() });
    getOptions.mockResolvedValue([
      userOption(17, "张三", "employee017"),
      userOption(18, "李四", "employee018"),
    ]);
    getFormData.mockResolvedValue({
      id: "5",
      title: "历史公告",
      targetType: 2,
      targetUserIds: [17, 99],
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("keeps historical selected ids that are missing from active options", async () => {
    const wrapper = mountDrawer();

    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    expect(select.props("modelValue")).toEqual([17, 99]);
    expect(select.props("multiple")).toBe(true);
    expect(select.props("filterable")).toBe(true);
    expect(optionLabels(select)).toContain("张三");
    expect(optionLabels(select)).toContain("用户 99");
    expect(select.findAllComponents(ElOptionStub)[0].props("value")).toBe(17);

    let submittedPayload: Record<string, unknown> | undefined;
    updateNotice.mockImplementation(async (_id: string, payload: Record<string, unknown>) => {
      submittedPayload = { ...payload, targetUserIds: [...(payload.targetUserIds as number[])] };
    });
    wrapper.findComponent(ProFormDrawerStub).vm.$emit("submit");
    await vi.waitFor(() => expect(submittedPayload).toBeDefined());
    expect(updateNotice).toHaveBeenCalledWith("5", expect.anything());
    expect(submittedPayload).toEqual(expect.objectContaining({ targetUserIds: [17, 99] }));
  });

  it("ignores empty string ids instead of creating user 0", async () => {
    getFormData.mockResolvedValue({
      id: "5",
      title: "历史公告",
      targetType: 2,
      targetUserIds: "",
    });
    const wrapper = mountDrawer();

    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    expect(select.props("modelValue")).toEqual([]);
    expect(optionLabels(select)).not.toContain("用户 0");
  });

  it("trims comma-separated ids and drops empty segments", async () => {
    getFormData.mockResolvedValue({
      id: "5",
      title: "历史公告",
      targetType: 2,
      targetUserIds: "1, 2,,",
    });
    const wrapper = mountDrawer();

    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    expect(select.props("modelValue")).toEqual([1, 2]);
    expect(optionLabels(select)).toEqual(expect.arrayContaining(["用户 1", "用户 2"]));
    expect(optionLabels(select)).not.toContain("用户 0");
  });

  it("drops null and blank array entries while keeping numeric ids", async () => {
    getFormData.mockResolvedValue({
      id: "5",
      title: "历史公告",
      targetType: 2,
      targetUserIds: [null, "", " ", 2],
    });
    const wrapper = mountDrawer();

    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    expect(select.props("modelValue")).toEqual([2]);
    expect(optionLabels(select)).toContain("用户 2");
    expect(optionLabels(select)).not.toContain("用户 0");
  });

  it("hides a removed historical recipient and saves without it", async () => {
    const wrapper = mountDrawer();
    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    expect(optionLabels(select)).toEqual(["张三", "李四", "用户 99"]);

    select.vm.$emit("update:modelValue", [17]);
    await nextTick();

    expect(optionLabels(select)).toEqual(["张三", "李四"]);
    expect(optionLabels(select)).not.toContain("用户 99");

    let submittedPayload: Record<string, unknown> | undefined;
    updateNotice.mockImplementation(async (_id: string, payload: Record<string, unknown>) => {
      submittedPayload = { ...payload, targetUserIds: [...(payload.targetUserIds as number[])] };
    });
    wrapper.findComponent(ProFormDrawerStub).vm.$emit("submit");
    await vi.waitFor(() => expect(submittedPayload).toBeDefined());
    expect(submittedPayload).toEqual(expect.objectContaining({ targetUserIds: [17] }));
  });

  it("restores the placeholder only while the historical id is selected again", async () => {
    const wrapper = mountDrawer();
    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    select.vm.$emit("update:modelValue", [17]);
    await nextTick();
    expect(optionLabels(select)).toEqual(["张三", "李四"]);

    select.vm.$emit("update:modelValue", [17, 99]);
    await nextTick();
    expect(optionLabels(select)).toEqual(["张三", "李四", "用户 99"]);

    select.vm.$emit("update:modelValue", [99]);
    await nextTick();
    expect(optionLabels(select)).toEqual(["张三", "李四", "用户 99"]);
  });

  it("drops stale edit options after closing and opening create", async () => {
    const editOptions = deferred<UserOption[]>();
    const createOptions = deferred<UserOption[]>();
    getOptions
      .mockReset()
      .mockReturnValueOnce(editOptions.promise)
      .mockReturnValueOnce(createOptions.promise);
    const wrapper = mountDrawer();

    void wrapper.vm.openEdit("5");
    await flushPromises();
    expect(userSelect(wrapper).props("modelValue")).toEqual([17, 99]);

    wrapper.findComponent(ProFormDrawerStub).vm.$emit("close");
    await nextTick();
    void wrapper.vm.openCreate();
    await nextTick();

    wrapper.findComponent(ElRadioGroupStub).vm.$emit("update:modelValue", 2);
    await nextTick();
    const select = userSelect(wrapper);
    expect(optionLabels(select)).toEqual([]);

    editOptions.resolve([
      userOption(17, "张三", "employee017"),
      userOption(18, "李四", "employee018"),
    ]);
    await flushPromises();
    expect(optionLabels(select)).toEqual([]);

    createOptions.resolve([
      userOption(17, "张三", "employee017"),
      userOption(18, "李四", "employee018"),
    ]);
    await flushPromises();
    expect(optionLabels(select)).toEqual(["张三", "李四"]);
    expect(optionLabels(select)).not.toContain("用户 99");
  });

  it("filters options by pinyin and clears the term when the dropdown closes", async () => {
    const wrapper = mountDrawer();
    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    select.props("filterMethod")?.("zs");
    await nextTick();
    expect(optionLabels(select)).toEqual(["张三"]);

    select.vm.$emit("visible-change", false);
    await nextTick();
    expect(optionLabels(select)).toEqual(["张三", "李四", "用户 99"]);
  });

  it("clears the search term when the drawer is reset before reopening", async () => {
    const wrapper = mountDrawer();
    await wrapper.vm.openEdit("5");
    await nextTick();

    const select = userSelect(wrapper);
    select.props("filterMethod")?.("nobody");
    await nextTick();
    expect(optionLabels(select)).toEqual([]);

    await wrapper.vm.openEdit("5");
    await nextTick();
    expect(optionLabels(userSelect(wrapper))).toEqual(["张三", "李四", "用户 99"]);
  });

  it("closes the select and resets previousQuery after one Escape", async () => {
    const wrapper = mountDrawer({ realSelect: true });
    await wrapper.vm.openEdit("5");
    await flushPromises();

    const select = realUserSelect(wrapper);
    const input = select.find("input");
    await input.setValue("z");
    await nextTick();
    await flushPromises();
    expect(renderedDropdownTexts()).toContain("张三");
    expect(renderedDropdownTexts()).not.toContain("李四");

    await input.trigger("keydown", { key: "Escape" });
    await nextTick();
    await flushPromises();

    expect((input.element as HTMLInputElement).value).toBe("");
    expect(input.attributes("aria-expanded")).toBe("false");
    expect(wrapper.findComponent(ProFormDrawerStub).props("modelValue")).toBe(true);

    await input.trigger("click");
    await nextTick();
    await flushPromises();
    expect(renderedDropdownTexts()).toContain("李四");

    await input.setValue("z");
    await nextTick();
    await flushPromises();
    expect(renderedDropdownTexts()).toContain("张三");
    expect(renderedDropdownTexts()).not.toContain("李四");
    expect(renderedDropdownTexts()).not.toContain("用户 99");
  });
});
