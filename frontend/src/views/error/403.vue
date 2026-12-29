<template>
  <div class="error-page">
    <div class="error-page__visual" aria-hidden="true">
      <img src="@/assets/images/401.svg" alt="" class="error-page__image" />
    </div>
    <div class="error-page__content">
      <p class="error-page__code">403</p>
      <h1 class="error-page__title">{{ t("error.forbiddenTitle") }}</h1>
      <p class="error-page__desc">{{ t("error.forbiddenDesc") }}</p>
      <div class="error-page__actions">
        <el-button type="primary" round class="error-page__btn" @click="router.push('/dashboard')">
          <AppIcon name="dashboard" :size="16" />
          {{ t("error.backHome") }}
        </el-button>
        <el-button round class="error-page__btn" @click="handleGoBack">
          <AppIcon name="arrow-left" :size="16" />
          {{ t("error.goBack") }}
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";

defineOptions({ name: "Page403" });
const router = useRouter();
const { t } = useI18n();

// 直接打开 403 时可能没有站内历史，退回工作台避免把用户带出应用
function handleGoBack() {
  if (window.history.state?.back) {
    router.back();
    return;
  }
  void router.push("/dashboard");
}
</script>

<style lang="scss" scoped>
@use "./error-page";
</style>
