<template>
  <section class="config-section">
    <h3 class="settings-section-title">{{ t("settings.theme") }}</h3>

    <div class="theme-segmented" role="radiogroup" :aria-label="t('settings.theme')">
      <button
        type="button"
        role="radio"
        :aria-checked="!isDark"
        :class="['theme-segmented__item', { 'is-active': !isDark }]"
        @click="handleThemeChange(false)"
      >
        <AppIcon name="sun" :size="15" />
        <span>{{ t("login.light") }}</span>
      </button>
      <button
        type="button"
        role="radio"
        :aria-checked="isDark"
        :class="['theme-segmented__item', { 'is-active': isDark }]"
        @click="handleThemeChange(true)"
      >
        <AppIcon name="moon" :size="15" />
        <span>{{ t("login.dark") }}</span>
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ThemeMode } from "@/enums";
import { useSettingsStore } from "@/store";
import AppIcon from "@/components/AppIcon/index.vue";

const { t } = useI18n();
const settingsStore = useSettingsStore();

const isDark = ref<boolean>(settingsStore.theme === ThemeMode.DARK);

function handleThemeChange(isDarkMode: boolean) {
  isDark.value = isDarkMode;
  settingsStore.updateTheme(isDarkMode ? ThemeMode.DARK : ThemeMode.LIGHT);
}

function syncLocalState() {
  isDark.value = settingsStore.theme === ThemeMode.DARK;
}

defineExpose({
  syncLocalState,
});
</script>

<style lang="scss" scoped>
.config-section {
  min-width: 0;
}

.settings-section-title {
  margin: 0 0 10px;
  font-size: 12px;
  font-weight: 600;
  color: var(--ff-color-text-secondary);
  letter-spacing: 0.02em;
}

.theme-segmented {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4px;
  padding: 3px;
  background: var(--el-fill-color);
  border: 1px solid var(--ff-line);
  border-radius: var(--ff-radius-control);
}

.theme-segmented__item {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  justify-content: center;
  height: 34px;
  padding: 0 10px;
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  color: var(--ff-color-text-secondary);
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 6px;
  transition:
    color var(--ff-duration-fast) var(--ff-ease-standard),
    background-color var(--ff-duration-fast) var(--ff-ease-standard),
    box-shadow var(--ff-duration-fast) var(--ff-ease-standard);

  &:focus-visible {
    outline: 2px solid var(--ff-iri-b);
    outline-offset: 2px;
  }

  &.is-active {
    font-weight: 600;
    color: var(--ff-color-text-primary);
    background: var(--ff-color-bg-sheet);
    box-shadow:
      0 1px 2px rgba(15, 23, 42, 0.08),
      inset 0 0 0 1px var(--ff-line);
  }
}
</style>
