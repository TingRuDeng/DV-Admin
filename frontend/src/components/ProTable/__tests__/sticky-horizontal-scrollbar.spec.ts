import { describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { defineComponent } from "vue";
import ProTable from "../index.vue";

vi.mock("@/store/modules/app-store", () => ({
  useAppStoreHook: () => ({ density: "compact", changeDensity: vi.fn() }),
}));

const ElTableStub = defineComponent({
  name: "ElTable",
  inheritAttrs: false,
  props: {
    scrollbarTabindex: { type: [Number, String], default: undefined },
  },
  template: `
    <div class="el-table-stub" :class="$attrs.class" :data-tabindex="scrollbarTabindex">
      <slot />
    </div>
  `,
});

const rows = [{ id: 1 }, { id: 2 }];

function renderTable(props: Record<string, unknown> = {}, attrs: Record<string, unknown> = {}) {
  return mount(ProTable, {
    props: { data: rows, ...props },
    attrs,
    global: {
      directives: { loading: {} },
      stubs: {
        "el-table": ElTableStub,
        "el-tooltip": true,
        DataPanel: { template: "<section><slot /><slot name='footer' /></section>" },
        Pagination: true,
      },
    },
  });
}

describe("ProTable 吸底横向滚动条", () => {
  it("默认关闭，不添加吸底类也不劫持键盘焦点", () => {
    const table = renderTable().get(".el-table-stub");

    expect(table.classes()).not.toContain("ff-table--sticky-x");
    expect(table.attributes("data-tabindex")).toBeUndefined();
  });

  it("显式开启且有数据时添加吸底类并开放键盘焦点", () => {
    const table = renderTable({ stickyHorizontalScrollbar: true }).get(".el-table-stub");

    expect(table.classes()).toContain("ff-table--sticky-x");
    expect(table.attributes("data-tabindex")).toBe("0");
  });

  it("空数据时自动禁用，不破坏原有表格状态", () => {
    const table = renderTable({ stickyHorizontalScrollbar: true, data: [] }).get(".el-table-stub");

    expect(table.classes()).not.toContain("ff-table--sticky-x");
    expect(table.attributes("data-tabindex")).toBeUndefined();
  });

  it("固定 height 或 max-height 时自动禁用", () => {
    for (const attrs of [{ height: 320 }, { "max-height": 320 }, { maxHeight: 320 }]) {
      const table = renderTable({ stickyHorizontalScrollbar: true }, attrs).get(".el-table-stub");

      expect(table.classes(), JSON.stringify(attrs)).not.toContain("ff-table--sticky-x");
    }
  });

  it("空字符串高度不视为固定高度，吸底仍然生效", () => {
    const table = renderTable({ stickyHorizontalScrollbar: true }, { height: "" }).get(
      ".el-table-stub"
    );

    expect(table.classes()).toContain("ff-table--sticky-x");
    expect(table.attributes("data-tabindex")).toBe("0");
  });

  it("原生滚动条开启时自动禁用", () => {
    for (const attrs of [{ "native-scrollbar": "" }, { nativeScrollbar: true }]) {
      const table = renderTable({ stickyHorizontalScrollbar: true }, attrs).get(".el-table-stub");

      expect(table.classes(), JSON.stringify(attrs)).not.toContain("ff-table--sticky-x");
    }
  });

  it("调用方显式传入 scrollbar-tabindex 时优先保留", () => {
    const kebab = renderTable(
      { stickyHorizontalScrollbar: true },
      { "scrollbar-tabindex": "5" }
    ).get(".el-table-stub");
    const camel = renderTable({ stickyHorizontalScrollbar: true }, { scrollbarTabindex: 7 }).get(
      ".el-table-stub"
    );

    expect(kebab.attributes("data-tabindex")).toBe("5");
    expect(camel.attributes("data-tabindex")).toBe("7");
  });

  it("挂载后动态传入 scrollbar-tabindex 时覆盖自动焦点值", async () => {
    const wrapper = renderTable({ stickyHorizontalScrollbar: true });
    expect(wrapper.get(".el-table-stub").attributes("data-tabindex")).toBe("0");

    await wrapper.setProps({ "scrollbar-tabindex": "-1" } as never);

    expect(wrapper.get(".el-table-stub").attributes("data-tabindex")).toBe("-1");
  });
});
