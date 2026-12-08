import { beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { defineComponent, h, nextTick } from "vue";
import NoticeFormDrawer from "../NoticeFormDrawer.vue";

const { getOptions, getFormData } = vi.hoisted(() => ({
  getOptions: vi.fn(),
  getFormData: vi.fn(),
}));

vi.mock("@/api/system/user-api", () => ({
  default: { getOptions },
}));

vi.mock("@/api/system/notice-api", () => ({
  default: {
    getFormData,
    create: vi.fn(),
    update: vi.fn(),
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
      validate: () => undefined,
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

function mountDrawer() {
  return mount(NoticeFormDrawer, {
    global: {
      stubs: {
        ProFormDrawer: ProFormDrawerStub,
        "el-form-item": ElFormItemStub,
        "el-select": ElSelectStub,
        "el-option": ElOptionStub,
        "el-input": true,
        "el-radio-group": true,
        "el-radio": true,
        WangEditor: true,
      },
    },
  });
}

function userSelect(wrapper: ReturnType<typeof mountDrawer>) {
  const select = wrapper
    .findAllComponents(ElSelectStub)
    .find((item) => item.props("placeholder") === "请选择指定用户");
  if (!select) {
    throw new Error("未找到指定用户下拉框");
  }
  return select;
}

function optionLabels(select: ReturnType<typeof userSelect>) {
  return select.findAllComponents(ElOptionStub).map((option) => option.props("label"));
}

describe("NoticeFormDrawer user selector", () => {
  beforeEach(() => {
    getOptions.mockReset();
    getFormData.mockReset();
    getOptions.mockResolvedValue([
      {
        id: 17,
        value: 17,
        label: "张三",
        username: "employee017",
        namePinyin: "zhangsan",
        namePinyinInitials: "zs",
      },
      {
        id: 18,
        value: 18,
        label: "李四",
        username: "employee018",
        namePinyin: "lisi",
        namePinyinInitials: "ls",
      },
    ]);
    getFormData.mockResolvedValue({
      id: "5",
      title: "历史公告",
      targetType: 2,
      targetUserIds: [17, 99],
    });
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
});
