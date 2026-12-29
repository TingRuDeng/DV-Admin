<template>
  <section class="config-section">
    <h3 class="settings-section-title">{{ t("settings.navigation") }}</h3>

    <div class="layout-select">
      <div class="layout-grid">
        <el-tooltip
          v-for="item in layoutOptions"
          :key="item.value"
          :content="item.label"
          placement="bottom"
        >
          <div
            role="button"
            tabindex="0"
            :class="[
              'layout-item',
              item.className,
              {
                'is-active': settingsStore.layout === item.value,
              },
            ]"
            @click="handleLayoutChange(item.value)"
            @keydown.enter.space="handleLayoutChange(item.value)"
          >
            <div class="layout-preview">
              <div
                v-if="item.value === LayoutMode.TOP || item.value === LayoutMode.MIX"
                class="layout-header"
              ></div>
              <div v-if="item.value !== LayoutMode.TOP" class="layout-sidebar"></div>
              <div v-if="item.value === LayoutMode.DOUBLE" class="layout-panel"></div>
              <div class="layout-main"></div>
            </div>
            <div class="layout-name">{{ item.label }}</div>
          </div>
        </el-tooltip>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { LayoutMode } from "@/enums";
import { useSettingsStore } from "@/store";
import type { LayoutOption } from "./types";

const { t } = useI18n();
const settingsStore = useSettingsStore();

// 语言切换后需要重新求值，避免设置面板保留旧语言文案
const layoutOptions = computed<LayoutOption[]>(() => [
  { value: LayoutMode.LEFT, label: t("settings.leftLayout"), className: "left" },
  { value: LayoutMode.TOP, label: t("settings.topLayout"), className: "top" },
  { value: LayoutMode.MIX, label: t("settings.mixLayout"), className: "mix" },
  { value: LayoutMode.DOUBLE, label: t("settings.doubleLayout"), className: "double" },
]);

function handleLayoutChange(layout: LayoutMode) {
  if (settingsStore.layout === layout) return;

  settingsStore.updateLayout(layout);
}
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

.layout-select {
  min-width: 0;
}

.layout-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.layout-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: center;
  width: 100%;
  padding: 6px 6px 7px;
  cursor: pointer;
  background: var(--ff-field-bg);
  border: 1px solid var(--ff-line);
  border-radius: var(--ff-radius-control);
  transition:
    background-color var(--ff-duration-fast) var(--ff-ease-standard),
    border-color var(--ff-duration-fast) var(--ff-ease-standard),
    box-shadow var(--ff-duration-fast) var(--ff-ease-standard);

  &:hover {
    background: var(--ff-hover);
    border-color: var(--ff-line-strong);
  }

  &:focus-visible {
    outline: 2px solid var(--ff-iri-b);
    outline-offset: 2px;
  }

  .layout-preview {
    position: relative;
    width: 100%;
    height: 44px;
    overflow: hidden;
    background: var(--el-fill-color-light);
    border: 1px solid var(--ff-line);
    border-radius: 5px;
  }

  .layout-header {
    position: absolute;
    top: 4px;
    right: 4px;
    left: 4px;
    height: 8px;
    background: var(--ff-iri-b);
    border-radius: 2px;
  }

  .layout-sidebar {
    position: absolute;
    top: 4px;
    bottom: 4px;
    left: 4px;
    width: 10px;
    background: var(--ff-iri-b) !important;
    border-radius: 2px;
  }

  .layout-panel {
    position: absolute;
    top: 4px;
    bottom: 4px;
    left: 12px;
    width: 9px;
    background: color-mix(in srgb, var(--ff-iri-b) 28%, transparent);
    border-radius: 2px;
  }

  .layout-main {
    position: absolute;
    top: 4px;
    right: 4px;
    bottom: 4px;
    left: 18px;
    background: var(--ff-color-bg-sheet);
    border: 1px solid var(--ff-line);
    border-radius: 2px;
  }

  .layout-name {
    font-size: 12px;
    line-height: 1.2;
    color: var(--ff-color-text-secondary);
    white-space: nowrap;
  }

  &.top {
    .layout-main {
      top: 16px;
      left: 4px;
    }
  }

  &.mix {
    .layout-sidebar {
      top: 16px;
    }

    .layout-main {
      top: 16px;
    }
  }

  &.double {
    .layout-sidebar {
      width: 6px;
    }

    .layout-main {
      left: 23px;
    }
  }

  &.is-active {
    background: var(--ff-color-bg-sheet);
    border-color: var(--ff-iri-b);
    box-shadow:
      0 0 0 1px var(--ff-iri-b),
      0 2px 8px -2px color-mix(in srgb, var(--ff-iri-b) 24%, transparent);

    .layout-name {
      font-weight: 600;
      color: var(--ff-iri-b);
    }
  }
}
</style>
