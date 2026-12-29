<template>
  <div class="error-page">
    <div class="error-page__visual" aria-hidden="true">
      <img src="@/assets/images/404.svg" alt="" class="error-page__image" />
    </div>
    <div class="error-page__content">
      <p class="error-page__code">404</p>
      <h1 class="error-page__title">{{ t("error.notFoundTitle") }}</h1>
      <p class="error-page__desc">{{ t("error.notFoundDesc") }}</p>
      <div class="error-page__actions">
        <el-button type="primary" round class="error-page__btn" @click="back">
          <AppIcon name="arrow-left" :size="16" />
          {{ t("error.backHome") }}
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";

defineOptions({ name: "Page404" });
const router = useRouter();
const { t } = useI18n();
const back = () => router.push("/");
</script>

<style lang="scss" scoped>
@use "./error-page";
</style>
