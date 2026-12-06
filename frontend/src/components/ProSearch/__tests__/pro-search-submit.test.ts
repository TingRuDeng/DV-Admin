import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import ProSearch from "../index.vue";

const stubs = {
  "el-form": { template: "<form><slot /></form>" },
  "el-form-item": { template: "<div><slot /></div>" },
  "el-input": true,
  "el-button": {
    emits: ["click"],
    template: `<button @click="$emit('click')"><slot /></button>`,
  },
};

function renderProSearch() {
  return mount(ProSearch, {
    props: { model: { keyword: "" } },
    slots: { default: "<el-form-item><el-input /></el-form-item>" },
    global: { stubs },
  });
}

describe("ProSearch 原生表单提交", () => {
  it("阻止原生 submit 刷新页面，且不隐式触发业务 submit", () => {
    const wrapper = renderProSearch();
    const event = new Event("submit", { bubbles: true, cancelable: true });

    wrapper.get("form").element.dispatchEvent(event);

    expect(event.defaultPrevented).toBe(true);
    expect(wrapper.emitted("submit")).toBeUndefined();
    wrapper.unmount();
  });

  it("点击主搜索按钮时正常触发 submit", async () => {
    const wrapper = renderProSearch();

    await wrapper.get(".ff-button-primary").trigger("click");

    expect(wrapper.emitted("submit")).toHaveLength(1);
    wrapper.unmount();
  });
});
