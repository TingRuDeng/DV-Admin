import { mount } from "@vue/test-utils";
import ElementPlus from "element-plus";
import { createPinia, setActivePinia } from "pinia";
import { defineComponent, h, nextTick } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";
import AppIcon from "@/components/AppIcon/index.vue";
import { useUserStoreHook } from "@/store/modules/user-store";
import UserPage from "../index.vue";

const { roleOptionsMock, loggerErrorMock, reloadMock } = vi.hoisted(() => ({
  roleOptionsMock: vi.fn(),
  loggerErrorMock: vi.fn(),
  reloadMock: vi.fn(),
}));

vi.mock("@/api/system/role-api", () => ({
  default: {
    getOptions: roleOptionsMock,
  },
}));

vi.mock("@/api/system/user-api", () => ({
  default: {
    deleteByIds: vi.fn(),
    export: vi.fn(),
    getPage: vi.fn().mockResolvedValue({ list: [], total: 0 }),
    retryBatchDelete: vi.fn(),
  },
}));

vi.mock("@/api/system/dept-api", () => ({
  default: {
    getList: vi.fn().mockResolvedValue([]),
  },
}));

vi.mock("@/plugins/realtime", () => ({
  cleanupRealtimeConnections: vi.fn(),
}));

vi.mock("@/utils/logger", () => ({
  createLogger: () => ({ error: loggerErrorMock }),
}));

const ProTableStub = defineComponent({
  name: "ProTable",
  props: {
    params: {
      type: Object,
      default: () => ({}),
    },
  },
  setup(_props, { expose }) {
    expose({ reload: reloadMock });
    return () => h("div", { class: "pro-table-stub" });
  },
});

const stubs = {
  BatchDeleteResultDialog: true,
  ColumnSelector: true,
  DeptTree: true,
  ProTable: ProTableStub,
  UserFormDrawer: true,
  UserImport: true,
  UserResetPasswordDialog: true,
};

function setUserPerms(perms: string[]) {
  const userStore = useUserStoreHook();
  userStore.userInfo.roles = [];
  userStore.userInfo.perms = perms;
}

function mountUserPage() {
  return mount(UserPage, {
    attachTo: document.body,
    global: {
      components: { AppIcon },
      directives: { hasPerm: () => undefined },
      plugins: [ElementPlus],
      stubs,
    },
  });
}

function findRoleSelect(wrapper: ReturnType<typeof mountUserPage>) {
  return wrapper
    .findAllComponents({ name: "ElSelect" })
    .find((select) => select.props("placeholder") === "角色");
}

function proTableParams(wrapper: ReturnType<typeof mountUserPage>) {
  return wrapper.findComponent(ProTableStub).props("params") as Record<string, unknown>;
}

describe("用户管理按角色筛选", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    sessionStorage.clear();
    vi.clearAllMocks();
    reloadMock.mockReset();
    roleOptionsMock.mockResolvedValue([{ id: 1, label: "管理员" }]);
  });

  it("无角色查询权限时不渲染下拉且不请求角色选项", async () => {
    setUserPerms(["system:users:query"]);
    const wrapper = mountUserPage();

    await nextTick();
    await nextTick();

    expect(findRoleSelect(wrapper)).toBeUndefined();
    expect(roleOptionsMock).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it("有权限时加载角色选项，选角色传递 roleId 且重置清空", async () => {
    setUserPerms(["system:users:query", "system:roles:query"]);
    const wrapper = mountUserPage();
    await nextTick();
    await nextTick();

    expect(roleOptionsMock).toHaveBeenCalledTimes(1);
    const roleSelect = findRoleSelect(wrapper);
    expect(roleSelect).toBeDefined();

    await roleSelect!.setValue(1);
    await nextTick();

    expect(proTableParams(wrapper).roleId).toBe(1);
    expect(roleSelect!.find(".ff-management-toolbar__filter-prefix").text()).toBe("角色");

    const resetButton = wrapper.get(".ff-management-toolbar__reset");
    expect(resetButton.attributes("disabled")).toBeUndefined();
    await resetButton.trigger("click");
    await nextTick();

    expect(proTableParams(wrapper).roleId).toBeUndefined();
    expect(roleSelect!.find(".ff-management-toolbar__filter-prefix").exists()).toBe(false);
    expect(reloadMock).toHaveBeenCalledWith(true);
    wrapper.unmount();
  });

  it("清空角色后移除前缀且重置按钮禁用", async () => {
    setUserPerms(["system:users:query", "system:roles:query"]);
    const wrapper = mountUserPage();
    await nextTick();
    await nextTick();

    const roleSelect = findRoleSelect(wrapper)!;
    await roleSelect.setValue(1);
    await nextTick();
    expect(roleSelect.find(".ff-management-toolbar__filter-prefix").exists()).toBe(true);

    await roleSelect.setValue(undefined);
    await nextTick();

    expect(proTableParams(wrapper).roleId).toBeUndefined();
    expect(roleSelect.find(".ff-management-toolbar__filter-prefix").exists()).toBe(false);
    expect(wrapper.get(".ff-management-toolbar__reset").attributes("disabled")).toBeDefined();
    wrapper.unmount();
  });

  it("角色选项请求自行失败时消费拒绝并记录错误", async () => {
    setUserPerms(["system:users:query", "system:roles:query"]);
    roleOptionsMock.mockRejectedValue(new Error("403 forbidden"));
    const wrapper = mountUserPage();

    await nextTick();
    await nextTick();

    expect(loggerErrorMock).toHaveBeenCalled();
    wrapper.unmount();
  });

  it("在途角色选项请求在页面卸载后完成或失败均不报错", async () => {
    setUserPerms(["system:users:query", "system:roles:query"]);
    let rejectOptions!: (error: Error) => void;
    roleOptionsMock.mockReturnValue(
      new Promise<OptionType[]>((_resolve, reject) => {
        rejectOptions = reject;
      })
    );
    const wrapper = mountUserPage();
    await nextTick();
    expect(roleOptionsMock).toHaveBeenCalledTimes(1);

    wrapper.unmount();
    rejectOptions(new Error("late failure"));
    await Promise.resolve();
    await nextTick();

    expect(loggerErrorMock).not.toHaveBeenCalled();
  });
});
