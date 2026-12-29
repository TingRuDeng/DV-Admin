import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent } from "vue";
import type { FormRules } from "element-plus";

vi.mock("@/api/system/notice-api", () => ({
  default: {
    create: vi.fn(),
    update: vi.fn(),
    getFormData: vi.fn(),
  },
}));

vi.mock("@/api/system/user-api", () => ({
  default: {
    getOptions: vi.fn(),
  },
}));

import NoticeFormDrawer from "../NoticeFormDrawer.vue";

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
  template: "<div class='pro-form-drawer-stub'><slot /></div>",
});

const stubs = {
  ProFormDrawer: ProFormDrawerStub,
  WangEditor: true,
  "el-form-item": { template: "<div class='el-form-item-stub'><slot /></div>" },
  "el-input": true,
  "el-select": true,
  "el-option": true,
  "el-radio-group": { template: "<div><slot /></div>" },
  "el-radio": true,
};

describe("NoticeFormDrawer content validator", () => {
  function mountValidator() {
    const wrapper = mount(NoticeFormDrawer, { global: { stubs } });
    const rules = wrapper.findComponent(ProFormDrawerStub).props("rules") as FormRules;
    const contentRules = rules.content as Array<{
      validator: (rule: unknown, value: unknown, callback: (error?: Error) => void) => void;
    }>;
    const validator = contentRules[0].validator;
    return (value: unknown) => {
      let error: Error | undefined;
      validator({}, value, (callbackError?: Error) => {
        error = callbackError;
      });
      return error;
    };
  }

  it("rejects undefined, blank html and nbsp placeholders", () => {
    const validate = mountValidator();

    expect(validate(undefined)).toBeInstanceOf(Error);
    expect(validate("")).toBeInstanceOf(Error);
    expect(validate("<p>   </p>")).toBeInstanceOf(Error);
    expect(validate("<p>&nbsp;</p>")).toBeInstanceOf(Error);
    expect(validate("<p>&#160;</p>")).toBeInstanceOf(Error);
  });

  it("accepts media/table html and plain text content", () => {
    const validate = mountValidator();

    expect(validate("<p><img src='/media/a.png'></p>")).toBeUndefined();
    expect(validate("<p><video src='/media/a.mp4'></video></p>")).toBeUndefined();
    expect(validate("<p><audio src='/media/a.mp3'></audio></p>")).toBeUndefined();
    expect(validate("<p><table></table></p>")).toBeUndefined();
    expect(validate("<p>正文内容</p>")).toBeUndefined();
  });
});
