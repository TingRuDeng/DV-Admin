<template>
  <section class="config-section">
    <h3 class="settings-section-title">{{ t("settings.interface") }}</h3>

    <div class="color-panel">
      <div class="color-panel__header">
        <span class="config-label">{{ t("settings.themeColor") }}</span>
        <div class="color-panel__tools">
          <code class="color-panel__hex">{{ selectedThemeColor.toUpperCase() }}</code>
          <el-color-picker
            v-model="selectedThemeColor"
            :predefine="colorPresets"
            size="small"
            popper-class="theme-picker-dropdown"
          />
        </div>
      </div>

      <div class="color-swatch-grid">
        <button
          v-for="preset in colorPresets"
          :key="preset"
          type="button"
          class="color-swatch"
          :class="{ 'is-active': isPresetActive(preset) }"
          :style="{ backgroundColor: preset }"
          :title="preset"
          :aria-label="preset"
          :aria-pressed="isPresetActive(preset)"
          @click="selectedThemeColor = preset"
        >
          <AppIcon v-if="isPresetActive(preset)" name="check" :size="13" />
        </button>
      </div>
    </div>

    <div class="config-list">
      <div class="config-item">
        <span class="config-label">{{ t("settings.showTagsView") }}</span>
        <el-switch v-model="settingsStore.showTagsView" />
      </div>

      <div v-if="settingsStore.layout === LayoutMode.LEFT" class="config-item">
        <span class="config-label">{{ t("settings.sidebarPeek") }}</span>
        <el-switch v-model="settingsStore.sidebarPeek" />
      </div>

      <div class="config-item">
        <span class="config-label">{{ t("settings.showAppLogo") }}</span>
        <el-switch v-model="settingsStore.showAppLogo" />
      </div>

      <div class="config-item">
        <span class="config-label">{{ t("settings.showWatermark") }}</span>
        <el-switch v-model="settingsStore.showWatermark" />
      </div>

      <div v-if="!isDark" class="config-item">
        <span class="config-label">{{ t("settings.sidebarColorScheme") }}</span>
        <el-radio-group v-model="sidebarColor" @change="changeSidebarColor">
          <el-radio :value="SidebarColor.CLASSIC_BLUE">
            {{ t("settings.classicBlue") }}
          </el-radio>
          <el-radio :value="SidebarColor.MINIMAL_WHITE">
            {{ t("settings.minimalWhite") }}
          </el-radio>
        </el-radio-group>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { LayoutMode, SidebarColor, ThemeMode } from "@/enums";
import { themeColorPresets } from "@/settings";
import { useSettingsStore } from "@/store";
import AppIcon from "@/components/AppIcon/index.vue";
import type { RadioGroupChangeValue, SidebarColorScheme } from "./types";

const { t } = useI18n();
const settingsStore = useSettingsStore();

const colorPresets = themeColorPresets;
const sidebarColor = ref<SidebarColorScheme>(settingsStore.sidebarColorScheme);

const isDark = computed(() => settingsStore.theme === ThemeMode.DARK);
const selectedThemeColor = computed({
  get: () => settingsStore.themeColor,
  set: (value) => settingsStore.updateThemeColor(value),
});

function isPresetActive(preset: string) {
  return selectedThemeColor.value.toUpperCase() === preset.toUpperCase();
}

function isSidebarColorScheme(value: RadioGroupChangeValue): value is SidebarColorScheme {
  return value === SidebarColor.CLASSIC_BLUE || value === SidebarColor.MINIMAL_WHITE;
}

function changeSidebarColor(val: RadioGroupChangeValue) {
  if (!isSidebarColorScheme(val)) {
    throw new Error(`不支持的侧边栏配色方案：${String(val)}`);
  }

  settingsStore.updateSidebarColorScheme(val);
}

function syncLocalState() {
  sidebarColor.value = settingsStore.sidebarColorScheme;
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

.color-panel {
  padding: 12px 14px;
  background: var(--ff-field-bg);
  border: 1px solid var(--ff-line);
  border-radius: var(--ff-radius-panel);
}

.color-panel__header {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
}

.color-panel__tools {
  display: inline-flex;
  gap: 8px;
  align-items: center;
}

.color-panel__hex {
  font-family: var(--ff-font-mono);
  font-size: 12px;
  color: var(--ff-color-text-secondary);
}

.color-swatch-grid {
  display: grid;
  grid-template-columns: repeat(10, minmax(0, 1fr));
  gap: 6px;
  margin-top: 10px;
}

.color-swatch {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  aspect-ratio: 1;
  padding: 0;
  color: #ffffff;
  cursor: pointer;
  background: transparent;
  border: 1px solid rgba(15, 23, 42, 0.12);
  border-radius: 6px;

  &.is-active {
    box-shadow:
      0 0 0 2px var(--ff-color-bg-sheet),
      0 0 0 3.5px var(--ff-color-text-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--ff-iri-b);
    outline-offset: 3px;
  }
}

.config-list {
  padding: 2px 14px;
  margin-top: 10px;
  background: var(--ff-field-bg);
  border: 1px solid var(--ff-line);
  border-radius: var(--ff-radius-panel);
}

.config-item {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  min-height: 44px;
  padding: 8px 0;
  border-bottom: 1px solid var(--ff-line);

  &:last-child {
    border-bottom: none;
  }
}

.config-label {
  font-size: 14px;
  font-weight: 400;
  color: var(--ff-color-text-primary);
}
</style>
