import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent } from "vue";
import InformationAPI from "@/api/information-api";
import UserAPI from "@/api/system/user-api";
import UserResetPasswordDialog from "../UserResetPasswordDialog.vue";

vi.mock("@/api/information-api", () => ({
  default: {
    getPasswordPolicy: vi.fn(),
  },
}));

vi.mock("@/api/system/user-api", () => ({
  default: {
    resetPassword: vi.fn(),
  },
}));

let formValid = true;

const ProDialogStub = defineComponent({
  name: "ProDialog",
  props: {
    modelValue: { type: Boolean, default: false },
    title: { type: String, default: "" },
    loading: { type: Boolean, default: false },
  },
  emits: ["update:modelValue", "submit", "cancel", "close"],
  template: "<section class='pro-dialog-stub'><h2>{{ title }}</h2><slot /></section>",
});

const ElFormStub = defineComponent({
  props: {
    model: { type: Object, default: () => ({}) },
    rules: { type: Object, default: () => ({}) },
  },
  setup(_, { expose }) {
    expose({
      validate: (callback: (valid: boolean) => void) => callback(formValid),
      resetFields: () => undefined,
      clearValidate: () => undefined,
    });
    return {};
  },
  template: "<form><slot /></form>",
});

const ElInputStub = defineComponent({
  props: {
    modelValue: { type: String, default: "" },
    type: { type: String, default: "text" },
    showPassword: { type: Boolean, default: false },
    autocomplete: { type: String, default: undefined },
    placeholder: { type: String, default: "" },
  },
  emits: ["update:modelValue"],
  template:
    "<input class='el-input-stub' :value='modelValue' @input=\"$emit('update:modelValue', $event.target.value)\" />",
});

const PasswordStrengthStub = defineComponent({
  name: "PasswordStrengthBar",
  props: { password: { type: String, default: "" } },
  template: "<div v-if='password' class='strength-stub' :data-password='password' />",
});

const stubs = {
  ProDialog: ProDialogStub,
  "el-form": ElFormStub,
  "el-form-item": { template: "<div class='el-form-item-stub'><slot /></div>" },
  "el-input": ElInputStub,
  PasswordStrengthBar: PasswordStrengthStub,
};

const messageSuccess = vi.fn();

describe("UserResetPasswordDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    formValid = true;
    (globalThis as Record<string, unknown>).ElMessage = { success: messageSuccess };
    vi.mocked(InformationAPI.getPasswordPolicy).mockResolvedValue({
      minLength: 15,
      maxLength: 128,
    });
    vi.mocked(UserAPI.resetPassword).mockResolvedValue({} as never);
  });

  it("loads policy, renders the strength bar, and submits the confirmed password", async () => {
    const wrapper = mount(UserResetPasswordDialog, { global: { stubs } });

    await (wrapper.vm as unknown as { open: (id: string, name?: string) => Promise<void> }).open(
      "u1",
      "admin"
    );
    await flushPromises();

    expect(InformationAPI.getPasswordPolicy).toHaveBeenCalledTimes(1);
    expect(wrapper.find(".pro-dialog-stub h2").text()).toBe("重置密码");
    expect(wrapper.find(".ff-reset-password__hint").text()).toContain("admin");

    const inputs = wrapper.findAll(".el-input-stub");
    await inputs[0].setValue("ValidPassword123!");
    await inputs[1].setValue("ValidPassword123!");

    expect(wrapper.find(".strength-stub").attributes("data-password")).toBe("ValidPassword123!");

    formValid = false;
    await wrapper.findComponent(ProDialogStub).vm.$emit("submit");
    await flushPromises();
    expect(UserAPI.resetPassword).not.toHaveBeenCalled();

    formValid = true;
    await wrapper.findComponent(ProDialogStub).vm.$emit("submit");
    await flushPromises();

    expect(UserAPI.resetPassword).toHaveBeenCalledWith(
      "u1",
      "ValidPassword123!",
      "ValidPassword123!"
    );
    expect(wrapper.emitted("success")).toHaveLength(1);
    expect(messageSuccess).toHaveBeenCalledWith("密码重置成功");
  });

  it("resets form state when the dialog is cancelled", async () => {
    const wrapper = mount(UserResetPasswordDialog, { global: { stubs } });
    await (wrapper.vm as unknown as { open: (id: string, name?: string) => Promise<void> }).open(
      "u2",
      "editor"
    );
    await flushPromises();

    const inputs = wrapper.findAll(".el-input-stub");
    await inputs[0].setValue("ValidPassword123!");

    await wrapper.findComponent(ProDialogStub).vm.$emit("cancel");

    expect(wrapper.find(".strength-stub").exists()).toBe(false);
  });

  it("keeps the dialog closed when the password policy cannot be loaded", async () => {
    vi.mocked(InformationAPI.getPasswordPolicy).mockRejectedValue(new Error("policy failed"));
    const wrapper = mount(UserResetPasswordDialog, { global: { stubs } });

    await (wrapper.vm as unknown as { open: (id: string, name?: string) => Promise<void> }).open(
      "u3",
      "visitor"
    );
    await flushPromises();

    expect(wrapper.findComponent(ProDialogStub).props("modelValue")).toBe(false);
  });

  it("resets submitting and keeps the reopened dialog when an older submit resolves late", async () => {
    let resolveReset!: () => void;
    vi.mocked(UserAPI.resetPassword).mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveReset = resolve;
      }) as never
    );
    const wrapper = mount(UserResetPasswordDialog, { global: { stubs } });
    const open = (userId: string, userName?: string) =>
      (wrapper.vm as unknown as { open: (id: string, name?: string) => Promise<void> }).open(
        userId,
        userName
      );

    await open("u1", "admin");
    await flushPromises();
    const inputs = wrapper.findAll(".el-input-stub");
    await inputs[0].setValue("ValidPassword123!");
    await inputs[1].setValue("ValidPassword123!");
    await wrapper.findComponent(ProDialogStub).vm.$emit("submit");
    await flushPromises();

    expect(UserAPI.resetPassword).toHaveBeenCalledWith(
      "u1",
      "ValidPassword123!",
      "ValidPassword123!"
    );
    expect(wrapper.findComponent(ProDialogStub).props("loading")).toBe(true);

    // 提交在途时重新打开另一用户的弹窗，加载态必须立即复位
    await open("u2", "editor");
    await flushPromises();
    expect(wrapper.findComponent(ProDialogStub).props("loading")).toBe(false);
    expect(wrapper.findComponent(ProDialogStub).props("modelValue")).toBe(true);

    // 旧提交迟到成功，不得关闭新弹窗，也不得改动新目标用户
    resolveReset();
    await flushPromises();
    expect(wrapper.findComponent(ProDialogStub).props("modelValue")).toBe(true);
    expect(UserAPI.resetPassword).toHaveBeenCalledTimes(1);
    expect(wrapper.find(".ff-reset-password__hint").text()).toContain("editor");
  });
});
