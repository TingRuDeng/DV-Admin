import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent } from "vue";
import Pagination from "../Pagination/index.vue";

const ElPaginationStub = defineComponent({
  name: "ElPagination",
  props: {
    total: { type: Number, default: 0 },
    currentPage: { type: Number, default: 1 },
    pageSize: { type: Number, default: 10 },
  },
  emits: ["update:currentPage", "update:pageSize", "size-change", "current-change"],
  template: "<div class='el-pagination-stub' :data-total='total' />",
});

const stubs = {
  "el-scrollbar": { template: "<div><slot /></div>" },
  "el-pagination": ElPaginationStub,
};

function mountPagination(props: { total: number; page: number; limit?: number }) {
  return mount(Pagination, {
    props: { limit: 10, ...props },
    global: { stubs },
  });
}

describe("Pagination total watcher", () => {
  it("moves back to page one without emitting pagination when total becomes zero", async () => {
    const wrapper = mountPagination({ total: 45, page: 3 });

    await wrapper.setProps({ total: 0 });

    expect(wrapper.emitted("update:page")?.at(-1)).toEqual([1]);
    expect(wrapper.emitted("pagination")).toBeUndefined();
  });

  it("clamps to the last page and notifies the parent when total shrinks", async () => {
    const wrapper = mountPagination({ total: 200, page: 5 });

    await wrapper.setProps({ total: 20 });

    expect(wrapper.emitted("update:page")?.at(-1)).toEqual([2]);
    expect(wrapper.emitted("pagination")?.at(-1)).toEqual([{ page: 2, limit: 10 }]);
  });

  it("stays quiet when the current page is still in range", async () => {
    const wrapper = mountPagination({ total: 20, page: 1 });

    await wrapper.setProps({ total: 30 });

    expect(wrapper.emitted("pagination")).toBeUndefined();
  });
});
