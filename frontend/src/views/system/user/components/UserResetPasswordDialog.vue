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
        <PasswordStrengthBar :password="formData.newPassword" class="ff-reset-password__strength" />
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
  resetForm();
  dialogVisible.value = false;
  formData.userId = userId;
  username.value = userName ?? "";

  try {
    policy.value = await InformationAPI.getPasswordPolicy();
  } catch {
    // 策略拉取失败时保持弹窗关闭，用户可再次点击重置密码重试
    policy.value = null;
    return;
  }

  dialogVisible.value = true;
}

function handleSubmit() {
  formRef.value?.validate(async (valid) => {
    if (!valid || !formData.userId) {
      return;
    }

    submitting.value = true;
    try {
      await UserAPI.resetPassword(formData.userId, formData.newPassword, formData.confirmPassword);
      ElMessage.success("密码重置成功");
      emit("success");
      dialogVisible.value = false;
    } finally {
      submitting.value = false;
    }
  });
}

function handleCancel() {
  resetForm();
}

function handleClose() {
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
