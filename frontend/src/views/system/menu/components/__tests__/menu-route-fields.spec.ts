import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent } from "vue";
import type { MenuForm } from "@/api/system/menu-api";
import MenuRouteFields from "../MenuRouteFields.vue";

const ElFormItemStub = defineComponent({
  name: "ElFormItem",
  props: {
    prop: { type: String, default: "" },
    label: { type: String, default: "" },
  },
  template: "<div class='el-form-item-stub' :data-prop='prop' :data-label='label'><slot /></div>",
});

describe("MenuRouteFields", () => {
  it("binds external link input to routePath so required rule applies", () => {
    const wrapper = mount(MenuRouteFields, {
      props: {
        model: { type: "EXTLINK", routePath: "" } as MenuForm,
      },
      global: {
        stubs: {
          AppIcon: true,
          "el-form-item": ElFormItemStub,
          "el-input": true,
          "el-tooltip": { template: "<div><slot /><slot name='content' /></div>" },
          MenuRouteParamsEditor: true,
        },
      },
    });

    const fields = wrapper.findAll(".el-form-item-stub");
    expect(fields).toHaveLength(1);
    expect(fields[0].attributes("data-prop")).toBe("routePath");
    expect(fields[0].attributes("data-label")).toBe("外链地址");
  });
});
