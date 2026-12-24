<template>
  <div class="ff-login-page">
    <header class="ff-login-page__top">
      <div class="ff-login-page__actions">
        <el-tooltip :content="t('login.themeToggle')" placement="bottom">
          <CommonWrapper>
            <DarkModeSwitch />
          </CommonWrapper>
        </el-tooltip>
        <el-tooltip :content="t('login.languageToggle')" placement="bottom">
          <CommonWrapper>
            <LangSelect size="text-20px" />
          </CommonWrapper>
        </el-tooltip>
      </div>
    </header>

    <main class="ff-login-page__main" aria-labelledby="login-page-title">
      <section class="ff-login-page__slab">
        <header class="ff-login-page__brand">
          <img
            class="ff-login-page__logo"
            :src="logoUrl"
            alt=""
            aria-hidden="true"
            width="36"
            height="36"
            decoding="async"
          />
          <h1 id="login-page-title" class="ff-login-page__title">{{ defaultSettings.title }}</h1>
        </header>

        <transition name="fade" mode="out-in">
          <component :is="formComponents[component]" v-model="component" class="login-form" />
        </transition>
      </section>
    </main>

    <footer class="ff-login-page__version">v{{ defaultSettings.version }}</footer>
  </div>
</template>

<script setup lang="ts">
import { defaultSettings } from "@/settings";
import logoUrl from "@/assets/logo.png";
import CommonWrapper from "@/components/CommonWrapper/index.vue";
import DarkModeSwitch from "@/components/DarkModeSwitch/index.vue";
import LangSelect from "@/components/LangSelect/index.vue";

type LayoutMap = "login" | "register" | "resetPwd";

const { t } = useI18n();
const component = shallowRef<LayoutMap>("login");
const formComponents = {
  login: defineAsyncComponent(() => import("./components/Login.vue")),
  register: defineAsyncComponent(() => import("./components/Register.vue")),
  resetPwd: defineAsyncComponent(() => import("./components/ResetPwd.vue")),
};
</script>

<style lang="scss" scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 180ms var(--ff-ease-out);
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .fade-enter-active,
  .fade-leave-active {
    transition: none;
  }
}
</style>
