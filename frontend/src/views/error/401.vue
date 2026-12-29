<template>
  <div class="error-page">
    <div class="error-page__visual" aria-hidden="true">
      <img src="@/assets/images/401.svg" alt="" class="error-page__image" />
    </div>
    <div class="error-page__content">
      <p class="error-page__code">401</p>
      <h1 class="error-page__title">{{ t("error.unauthorizedTitle") }}</h1>
      <p class="error-page__desc">{{ t("error.unauthorizedDesc") }}</p>
      <div class="error-page__actions">
        <el-button type="primary" round class="error-page__btn" @click="handlePrimary">
          <AppIcon name="dashboard" :size="16" />
          {{ isLoggedIn ? t("error.backHome") : t("error.relogin") }}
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
import { AuthStorage } from "@/utils/auth";

defineOptions({ name: "Page401" });
const router = useRouter();
const { t } = useI18n();

// 401 表示登录凭证失效：仍在登录态就回工作台，否则直接引导重新登录
const isLoggedIn = computed(() => Boolean(AuthStorage.getAccessToken()));

function handlePrimary() {
  void router.push(isLoggedIn.value ? "/dashboard" : "/login");
}

// 直接打开 401 时可能没有站内历史，退回工作台避免把用户带出应用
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
