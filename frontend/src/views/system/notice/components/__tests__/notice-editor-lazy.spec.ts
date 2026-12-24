import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import NoticeFormDrawer from "../NoticeFormDrawer.vue";

const editorState = vi.hoisted(() => ({
  loads: 0,
  mounts: 0,
  unmounts: 0,
}));

const noticeApi = vi.hoisted(() => ({
  getFormData: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
}));

const userApi = vi.hoisted(() => ({
  getOptions: vi.fn(),
}));

vi.mock("@/api/system/notice-api", () => ({
  default: {
    getFormData: noticeApi.getFormData,
    create: noticeApi.create,
    update: noticeApi.update,
  },
}));

vi.mock("@/api/system/user-api", () => ({
  default: {
    getOptions: userApi.getOptions,
  },
}));

vi.mock("@/components/WangEditor/index.vue", async () => {
  const { defineComponent, h, onBeforeUnmount } = await import("vue");
  editorState.loads += 1;
  return {
    __esModule: true,
    default: defineComponent({
      name: "WangEditor",
      props: {
        modelValue: { type: String, default: undefined },
      },
      emits: ["update:modelValue"],
      setup(props, { emit }) {
        editorState.mounts += 1;
        onBeforeUnmount(() => {
          editorState.unmounts += 1;
        });
        return () =>
          h("textarea", {
            class: "wang-editor-stub",
            value: props.modelValue ?? "",
            onInput: (event: Event) => {
              emit("update:modelValue", (event.target as HTMLTextAreaElement).value);
            },
          });
      },
    }),
  };
});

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

function mountDrawer() {
  return mount(NoticeFormDrawer, {
    global: {
      stubs: {
        ProFormDrawer: ProFormDrawerStub,
        "el-form-item": ElFormItemStub,
        "el-input": true,
        "el-radio-group": ElRadioGroupStub,
        "el-radio": true,
        "el-select": true,
        "el-option": true,
      },
    },
  });
}

describe("NoticeFormDrawer editor lazy loading", () => {
  beforeEach(() => {
    editorState.mounts = 0;
    editorState.unmounts = 0;
    noticeApi.getFormData.mockReset();
    noticeApi.create.mockReset();
    noticeApi.update.mockReset();
    userApi.getOptions.mockReset().mockResolvedValue([]);
    vi.stubGlobal("ElMessage", { success: vi.fn(), error: vi.fn(), warning: vi.fn() });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("does not render WangEditor while closed and mounts it on demand", async () => {
    const wrapper = mountDrawer();
    await flushPromises();

    expect(wrapper.find(".wang-editor-stub").exists()).toBe(false);
    expect(wrapper.findComponent({ name: "WangEditor" }).exists()).toBe(false);
    expect(editorState.loads).toBe(0);
    expect(editorState.mounts).toBe(0);

    await wrapper.vm.openCreate();
    await flushPromises();

    expect(wrapper.find(".wang-editor-stub").exists()).toBe(true);
    expect(wrapper.findComponent({ name: "WangEditor" }).exists()).toBe(true);
    expect(editorState.loads).toBe(1);
    expect(editorState.mounts).toBe(1);

    wrapper.findComponent(ProFormDrawerStub).vm.$emit("close");
    await flushPromises();
    await nextTick();

    expect(wrapper.find(".wang-editor-stub").exists()).toBe(false);
    expect(editorState.unmounts).toBe(1);
  });

  it("syncs fetched content in edit mode and does not keep stale content after reopening", async () => {
    noticeApi.getFormData.mockResolvedValue({
      id: "5",
      title: "历史公告",
      content: "<p>历史内容</p>",
      type: "1",
      level: "L",
      targetType: 1,
      targetUserIds: [],
    });
    const wrapper = mountDrawer();

    await wrapper.vm.openEdit("5");
    await flushPromises();

    let editor = wrapper.findComponent({ name: "WangEditor" });
    expect(editor.exists()).toBe(true);
    expect(editor.props("modelValue")).toBe("<p>历史内容</p>");

    await wrapper.find(".wang-editor-stub").setValue("<p>修改后</p>");
    await nextTick();
    expect(editor.props("modelValue")).toBe("<p>修改后</p>");

    wrapper.findComponent(ProFormDrawerStub).vm.$emit("close");
    await flushPromises();
    await nextTick();
    expect(wrapper.find(".wang-editor-stub").exists()).toBe(false);

    await wrapper.vm.openCreate();
    await flushPromises();

    editor = wrapper.findComponent({ name: "WangEditor" });
    expect(editor.exists()).toBe(true);
    expect(editor.props("modelValue") ?? "").toBe("");
  });
});
