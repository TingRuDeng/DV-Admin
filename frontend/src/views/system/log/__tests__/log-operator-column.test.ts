import { flushPromises, mount } from "@vue/test-utils";
import ElementPlus from "element-plus";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import AppIcon from "@/components/AppIcon/index.vue";
import PageShell from "@/components/PageShell/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import LogAPI from "@/api/system/log-api";
import type { LogPageVO } from "@/api/system/log-api";
import LogPage from "../index.vue";

// Element Plus 表格会把 MutationObserver 实例放进 Vue ref，happy-dom 的私有字段在 Proxy 下会抛错。
class NoopMutationObserver {
  observe() {}
  disconnect() {}
  takeRecords() {
    return [];
  }
}

vi.stubGlobal("MutationObserver", NoopMutationObserver);

vi.mock("@/api/system/log-api", () => ({
  default: {
    getPage: vi.fn(),
  },
}));

const rows = [
  { id: 1, username: "zhangsan", name: "张三", operation: "姓名优先" },
  { id: 2, username: "lisi", name: "", operation: "账号回退" },
  { id: 3, username: "", name: "", operation: "空值占位" },
];

function mountLogPage() {
  return mount(LogPage, {
    attachTo: document.body,
    global: {
      components: { AppIcon, PageShell, ProTable },
      directives: { hasPerm: () => undefined },
      plugins: [ElementPlus],
      stubs: {
        ColumnSelector: true,
        LogDetailDialog: true,
      },
    },
  });
}

describe("操作日志操作人列", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    sessionStorage.clear();
    vi.mocked(LogAPI.getPage).mockResolvedValue({
      list: rows as unknown as LogPageVO[],
      total: rows.length,
    });
  });

  it("优先显示姓名，缺失时回退账号，均为空时显示占位符", async () => {
    const wrapper = mountLogPage();

    await flushPromises();
    await wrapper.vm.$nextTick();

    const tableRows = wrapper.findAll(".el-table__body tbody tr");
    expect(tableRows).toHaveLength(rows.length);
    expect(tableRows.map((row) => row.findAll("td").at(1)?.text())).toEqual(["张三", "lisi", "—"]);

    await wrapper.unmount();
  }, 15000);

  it("操作人列宽 120、开启溢出提示，且筛选框使用姓名/用户名占位词", async () => {
    const wrapper = mountLogPage();

    await flushPromises();
    await wrapper.vm.$nextTick();

    const operatorColumn = wrapper
      .findAllComponents({ name: "ElTableColumn" })
      .find((column) => column.props("label") === "操作人");
    expect(operatorColumn).toBeDefined();
    expect(String(operatorColumn!.props("width"))).toBe("120");
    expect(operatorColumn!.props("showOverflowTooltip")).toBe(true);
    expect(wrapper.find('input[placeholder="姓名/用户名"]').exists()).toBe(true);

    await wrapper.unmount();
  }, 15000);
});
