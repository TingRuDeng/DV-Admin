<template>
  <ProDialog
    v-model="dialogVisible"
    title="重置密码"
    width="460px"
    :loading="submitting"
    @submit="handleSubmit"
    @cancel="handleCancel"
    @close="handleClose"
  >
    <p class="ff-reset-password__hint">为用户【{{ username }}】设置新密码</p>

    <el-form ref="formRef" :model="formData" :rules="rules" label-width="82px">
      <el-form-item label="新密码" prop="newPassword">
        <el-input
          v-model="formData.newPassword"
          type="password"
          show-password
          autocomplete="new-password"
          placeholder="请输入新密码"
        />
        <PasswordStrengthBar
          :password="formData.newPassword"
          :min-length="policy?.minLength ?? 15"
          class="ff-reset-password__strength"
        />
      </el-form-item>

      <el-form-item label="确认密码" prop="confirmPassword">
        <el-input
          v-model="formData.confirmPassword"
          type="password"
          show-password
          autocomplete="new-password"
          placeholder="请再次输入新密码"
        />
      </el-form-item>
    </el-form>
  </ProDialog>
</template>

<script setup lang="ts">
import type { FormInstance } from "element-plus";
import ProDialog from "@/components/ProDialog/index.vue";
import PasswordStrengthBar from "@/components/PasswordStrengthBar/index.vue";
import InformationAPI, { type PasswordPolicy } from "@/api/information-api";
import UserAPI from "@/api/system/user-api";
import { createUserResetPasswordRules } from "./user-reset-password-rules";

defineOptions({ name: "UserResetPasswordDialog" });

const emit = defineEmits<{
  success: [];
}>();

const formRef = ref<FormInstance | null>(null);
const dialogVisible = ref(false);
const submitting = ref(false);
const policy = ref<PasswordPolicy | null>(null);
const username = ref("");

const formData = reactive({
  userId: "",
  newPassword: "",
  confirmPassword: "",
});

// 每次打开/关闭递增，迟到的策略响应不得再打开已切换/关闭的弹窗
let loadSeq = 0;

const rules = createUserResetPasswordRules(
  () => policy.value,
  () => formData.newPassword
);

function resetForm() {
  formData.userId = "";
  formData.newPassword = "";
  formData.confirmPassword = "";
  policy.value = null;
  username.value = "";
  formRef.value?.resetFields();
  formRef.value?.clearValidate();
}

async function open(userId: string, userName?: string) {
  const seq = ++loadSeq;
  // 上一次在途提交因代数已变而不再复位 loading，重开时立即复位避免新弹窗卡在提交中
  submitting.value = false;
  resetForm();
  dialogVisible.value = false;
  formData.userId = userId;
  username.value = userName ?? "";

  try {
    const passwordPolicy = await InformationAPI.getPasswordPolicy();
    if (seq !== loadSeq) return;
    policy.value = passwordPolicy;
  } catch {
    // 策略拉取失败时保持弹窗关闭，用户可再次点击重置密码重试
    if (seq === loadSeq) {
      policy.value = null;
    }
    return;
  }

  if (seq !== loadSeq) return;
  dialogVisible.value = true;
}

function handleSubmit() {
  if (submitting.value) return;
  const submitSeq = loadSeq;
  // 快照本轮目标用户，避免校验回调异步读取到后续 open() 改写后的 userId
  const targetUserId = formData.userId;
  formRef.value?.validate(async (valid) => {
    // 校验回调是异步的，期间弹窗可能已关闭或切换用户，过期结果不得再提交
    if (submitSeq !== loadSeq || !dialogVisible.value) {
      if (submitSeq === loadSeq) {
        submitting.value = false;
      }
      return;
    }
    if (!valid || !targetUserId) {
      return;
    }

    submitting.value = true;
    try {
      await UserAPI.resetPassword(targetUserId, formData.newPassword, formData.confirmPassword);
      ElMessage.success("密码重置成功");
      emit("success");
      // 仅当仍是本次提交对应的弹窗时才关闭，避免误关期间重开的新弹窗
      if (submitSeq === loadSeq) {
        dialogVisible.value = false;
      }
    } finally {
      if (submitSeq === loadSeq) {
        submitting.value = false;
      }
    }
  });
}

function handleCancel() {
  // 取消即刻作废在途的打开流程，避免策略请求返回后把弹窗重新打开
  loadSeq += 1;
  submitting.value = false;
  resetForm();
}

function handleClose() {
  loadSeq += 1;
  submitting.value = false;
  resetForm();
}

defineExpose({ open });
</script>

<style lang="scss" scoped>
.ff-reset-password__hint {
  margin: 0 0 16px;
  font-size: 13px;
  color: var(--ff-color-text-secondary);
}

.ff-reset-password__strength {
  width: 100%;
}
</style>
