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
      <section class="ff-login-page__slab ff-login-page__slab--portal">
        <aside class="ff-login-page__hero">
          <div class="ff-login-page__lockup">
            <img class="ff-login-page__logo" :src="logoUrl" alt="" aria-hidden="true" />
            <span class="ff-login-page__brand-name">DV-Admin</span>
          </div>

          <div class="ff-login-page__hero-copy">
            <p class="ff-login-page__eyebrow">{{ t("login.portal.hero.eyebrow") }}</p>
            <h2 id="login-page-title" class="ff-login-page__hero-title">
              {{ defaultSettings.title }}
            </h2>
            <p class="ff-login-page__hero-description">
              {{ t("login.portal.hero.description") }}
            </p>
            <ul class="ff-login-page__highlights">
              <li
                v-for="highlight in capabilityHighlights"
                :key="highlight"
                class="ff-login-page__highlight"
              >
                {{ highlight }}
              </li>
            </ul>
          </div>

          <p class="ff-login-page__hero-meta">DV-Admin · v{{ defaultSettings.version }}</p>
        </aside>

        <div class="ff-login-page__panel">
          <header class="ff-login-page__panel-head">
            <p class="ff-login-page__welcome">{{ t("login.portal.welcome") }}</p>
            <p class="ff-login-page__subtitle">{{ t("login.subtitle") }}</p>
          </header>

          <transition name="fade" mode="out-in">
            <component :is="formComponents[component]" v-model="component" class="login-form" />
          </transition>
        </div>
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
const capabilityHighlights = computed(() => [
  t("login.portal.hero.highlights.0"),
  t("login.portal.hero.highlights.1"),
  t("login.portal.hero.highlights.2"),
]);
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
