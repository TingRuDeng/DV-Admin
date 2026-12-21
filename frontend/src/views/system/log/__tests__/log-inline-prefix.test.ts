import { mount } from "@vue/test-utils";
import ElementPlus from "element-plus";
import { createPinia, setActivePinia } from "pinia";
import { defineComponent, h } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";
import AppIcon from "@/components/AppIcon/index.vue";
import PageShell from "@/components/PageShell/index.vue";
import LogPage from "../index.vue";

vi.mock("@/api/system/log-api", () => ({
  default: {
    getPage: vi.fn().mockResolvedValue({ list: [], total: 0 }),
  },
}));

const ProTableStub = defineComponent({
  name: "ProTable",
  setup(_props, { expose }) {
    expose({ reload: vi.fn() });
    return () => h("div", { class: "pro-table-stub" });
  },
});

const stubs = {
  ColumnSelector: true,
  LogDetailDialog: true,
  ProTable: ProTableStub,
};

function mountLogPage() {
  return mount(LogPage, {
    attachTo: document.body,
    global: {
      components: { AppIcon, PageShell },
      directives: { hasPerm: () => undefined },
      plugins: [ElementPlus],
      stubs,
    },
  });
}

function prefixTexts(wrapper: ReturnType<typeof mountLogPage>) {
  return wrapper.findAll(".ff-management-toolbar__filter-prefix").map((node) => node.text());
}

async function setInput(
  wrapper: ReturnType<typeof mountLogPage>,
  placeholder: string,
  value: string
) {
  await wrapper.get(`input[placeholder="${placeholder}"]`).setValue(value);
}

async function selectValue(
  wrapper: ReturnType<typeof mountLogPage>,
  placeholder: string,
  value: unknown
) {
  const select = wrapper
    .findAllComponents({ name: "ElSelect" })
    .find((item) => item.props("placeholder") === placeholder);

  expect(select).toBeDefined();
  await select!.setValue(value);
}

describe("操作日志筛选工具栏前缀", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    sessionStorage.clear();
  });

  it("未填写条件时不渲染前缀并保留占位词", () => {
    const wrapper = mountLogPage();

    expect(prefixTexts(wrapper)).toEqual([]);
    expect(wrapper.find('input[placeholder="日志内容"]').exists()).toBe(true);
    expect(wrapper.find('input[placeholder="姓名/用户名"]').exists()).toBe(true);
    expect(wrapper.find('input[placeholder="完整请求 ID"]').exists()).toBe(true);
    expect(wrapper.text()).toContain("执行状态");
    expect(wrapper.text()).toContain("请求方法");

    wrapper.unmount();
  });

  it("输入文本与选择失败/请求方法后显示全部对应短前缀", async () => {
    const wrapper = mountLogPage();

    await setInput(wrapper, "姓名/用户名", "admin");
    await setInput(wrapper, "完整请求 ID", "req-1");
    await setInput(wrapper, "如 system.users", "system.users");
    await setInput(wrapper, "完整对象 ID", "object-1");
    await selectValue(wrapper, "执行状态", 0);
    await selectValue(wrapper, "请求方法", "POST");

    expect(prefixTexts(wrapper).sort()).toEqual(
      ["方法", "对象 ID", "对象类型", "操作人", "状态", "请求 ID"].sort()
    );

    wrapper.unmount();
  });

  it("展开收起高级筛选与点击重置后不残留旧前缀节点", async () => {
    const wrapper = mountLogPage();

    await setInput(wrapper, "如 system.users", "system.users");
    await selectValue(wrapper, "请求方法", "POST");
    expect(prefixTexts(wrapper).sort()).toEqual(["方法", "对象类型"].sort());

    const toggle = wrapper.findAll("button").find((button) => button.text().includes("展开筛选"));
    expect(toggle).toBeDefined();

    await toggle!.trigger("click");
    expect(prefixTexts(wrapper).sort()).toEqual(["方法", "对象类型"].sort());
    await toggle!.trigger("click");
    expect(prefixTexts(wrapper).sort()).toEqual(["方法", "对象类型"].sort());

    await wrapper.get(".ff-management-toolbar__reset").trigger("click");
    await wrapper.vm.$nextTick();

    expect(prefixTexts(wrapper)).toEqual([]);
    expect(
      (wrapper.find('input[placeholder="如 system.users"]').element as HTMLInputElement).value
    ).toBe("");

    wrapper.unmount();
  });
});
