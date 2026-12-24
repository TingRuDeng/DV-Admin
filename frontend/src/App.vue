<template>
  <el-config-provider :locale="locale" :size="ComponentSize.DEFAULT">
    <router-view />
    <!-- 开启水印：作为独立覆盖层渲染，避免切换开关时重建顶层 router-view -->
    <div v-if="showWatermark" class="fixed inset-0 pointer-events-none z-[9999]" aria-hidden="true">
      <el-watermark
        :font="{ color: fontColor }"
        :content="defaultSettings.watermarkContent"
        :z-index="9999"
        class="wh-full"
      />
    </div>
  </el-config-provider>
</template>

<script setup lang="ts">
import { useAppStore, useSettingsStore } from "@/store";
import { defaultSettings } from "@/settings";
import { ThemeMode, ComponentSize } from "@/enums";

const appStore = useAppStore();
const settingsStore = useSettingsStore();

const locale = computed(() => appStore.locale);
const showWatermark = computed(() => settingsStore.showWatermark);

// 明亮/暗黑主题水印字体颜色适配
const fontColor = computed(() => {
  return settingsStore.theme === ThemeMode.DARK ? "rgba(255, 255, 255, .15)" : "rgba(0, 0, 0, .15)";
});
</script>
