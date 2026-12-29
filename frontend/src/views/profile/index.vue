<template>
  <PageShell class="ff-profile-page">
    <div class="ff-profile-page__grid">
      <ProfileSidebar
        ref="profileSidebarRef"
        :avatar="userStore.userInfo.avatar"
        :profile="userProfile"
        @edit-account="handleOpenDialog(ProfileDialogType.ACCOUNT)"
        @file-change="handleFileChange"
        @upload-avatar="triggerFileUpload"
      />

      <div class="ff-profile-page__main">
        <ProfileInfoPanel :profile="userProfile" />
        <ProfileSecurityPanel @change-password="handleOpenDialog(ProfileDialogType.PASSWORD)" />
      </div>
    </div>

    <ProfileEditDialog
      ref="profileEditDialogRef"
      :dialog="dialog"
      :loading="submitting"
      :password-form="passwordChangeForm"
      :password-policy="passwordPolicy"
      :profile-form="userProfileForm"
      @update:visible="dialog.visible = $event"
      @submit="handleSubmit"
      @cancel="handleCancel"
    />
  </PageShell>
</template>

<script lang="ts" setup>
import InformationAPI, {
  UserProfile,
  ProfileForm,
  PasswordForm,
  PasswordPolicy,
} from "@/api/information-api";
import { useUserStoreHook } from "@/store";
import { createLogger } from "@/utils/logger";
import { resolveStaticAssetUrl } from "@/utils/static-asset-url";
import ProfileEditDialog from "./components/ProfileEditDialog.vue";
import ProfileInfoPanel from "./components/ProfileInfoPanel.vue";
import ProfileSecurityPanel from "./components/ProfileSecurityPanel.vue";
import ProfileSidebar from "./components/ProfileSidebar.vue";
import { ProfileDialogType, type ProfileDialogState } from "./types";

const profileLogger = createLogger("Profile");
const userStore = useUserStoreHook();

const userProfile = ref<UserProfile>({});

const dialog = reactive<ProfileDialogState>({
  visible: false,
  title: "",
  type: "",
});

const userProfileForm = reactive<ProfileForm>({});
const passwordChangeForm = reactive<PasswordForm>({});
const passwordPolicy = ref<PasswordPolicy | null>(null);

const profileSidebarRef = ref<InstanceType<typeof ProfileSidebar> | null>(null);
const profileEditDialogRef = ref<InstanceType<typeof ProfileEditDialog> | null>(null);

const submitting = ref(false);
// 打开弹窗的异步请求序号，账号/密码快速切换时丢弃迟到的密码策略
let dialogOpenSeq = 0;

/**
 * 打开弹窗
 * @param type 弹窗类型 ACCOUNT: 账号资料 PASSWORD: 修改密码
 */
const handleOpenDialog = async (type: ProfileDialogType) => {
  const seq = ++dialogOpenSeq;
  if (type === ProfileDialogType.PASSWORD) {
    passwordPolicy.value = null;
    try {
      const policy = await InformationAPI.getPasswordPolicy();
      if (seq !== dialogOpenSeq) return;
      passwordPolicy.value = policy;
    } catch {
      return;
    }
  }
  if (seq !== dialogOpenSeq) return;
  dialog.type = type;
  dialog.visible = true;
  switch (type) {
    case ProfileDialogType.ACCOUNT:
      dialog.title = "账号资料";
      userProfileForm.name = userProfile.value.name;
      userProfileForm.gender = userProfile.value.gender;
      break;
    case ProfileDialogType.PASSWORD:
      dialog.title = "修改密码";
      break;
  }
};

/**
 * 提交表单
 */
const handleSubmit = async () => {
  if (submitting.value) return;
  submitting.value = true;
  try {
    if (dialog.type === ProfileDialogType.ACCOUNT) {
      await InformationAPI.updateProfile(userProfileForm);
      ElMessage.success("账号资料修改成功");
      handleCancel();
      await loadUserProfile();
      // 顶栏等位置读取 store 中的昵称，这里同步刷新
      userStore.userInfo.name = userProfile.value.name;
    } else if (dialog.type === ProfileDialogType.PASSWORD) {
      const isValid = await profileEditDialogRef.value?.validatePasswordForm();
      if (!isValid) {
        return;
      }
      if (passwordChangeForm.newPassword !== passwordChangeForm.confirmPassword) {
        ElMessage.error("两次输入的密码不一致");
        return;
      }
      await InformationAPI.changePassword(passwordChangeForm);
      ElMessage.success("密码修改成功");
      handleCancel();
    }
  } finally {
    submitting.value = false;
  }
};

/**
 * 取消
 */
const handleCancel = () => {
  dialog.visible = false;
  if (dialog.type === ProfileDialogType.ACCOUNT) {
    profileEditDialogRef.value?.resetProfileForm();
  } else if (dialog.type === ProfileDialogType.PASSWORD) {
    profileEditDialogRef.value?.resetPasswordForm();
  }
};

const triggerFileUpload = () => {
  profileSidebarRef.value?.triggerFileUpload();
};

const handleFileChange = async (event: Event) => {
  const target = event.target as HTMLInputElement;
  const file = target.files ? target.files[0] : null;
  try {
    if (file) {
      const data = await InformationAPI.updateAvatar(file, { skipErrorMessage: true });
      const avatarUrl = resolveStaticAssetUrl(data.url ?? data.avatar);
      userStore.userInfo.avatar = avatarUrl;
      userProfile.value.avatar = avatarUrl;
    }
  } catch (error) {
    profileLogger.error("头像上传失败:", error);
    ElMessage.error("头像上传失败");
  } finally {
    // 清空文件输入，保证再次选择同一文件也能触发 change
    target.value = "";
  }
};

/** 加载用户信息 */
const loadUserProfile = async () => {
  const profile = await InformationAPI.getProfile();
  userProfile.value = {
    ...profile,
    avatar: resolveStaticAssetUrl(profile.avatar),
  };
};

onMounted(async () => {
  await loadUserProfile();
});
</script>
