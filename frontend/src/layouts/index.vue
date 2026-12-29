<template>
  <div class="layout-wrapper">
    <component :is="currentLayoutComponent" />

    <!-- 设置面板 - 独立于布局组件 -->
    <Settings v-if="isShowSettings && hasOpenedSettings" />
  </div>
</template>

<script setup lang="ts">
import { useRoute } from "vue-router";
import { defineAsyncComponent } from "vue";
import { useLayout } from "@/composables/layout/useLayout";
import LeftLayout from "@/layouts/modes/left/index.vue";
import { LayoutMode } from "@/enums/settings/layout-enum";
import { defaultSettings } from "@/settings";
import { storeToRefs } from "pinia";
import { useSettingsStore, useTagsViewStore } from "@/store";
import { useTagsRouteSync } from "@/layouts/components/TagsView/useTagsRouteSync";

const { currentLayout, isMobile } = useLayout();
const route = useRoute();
const settingsStore = useSettingsStore();
const { visitedViews } = storeToRefs(useTagsViewStore());
const { useRouteTagSync } = useTagsRouteSync(visitedViews);

// 路由页签同步挂在布局层，避免切换布局或标签栏重挂载导致同步中断
useRouteTagSync();

const TopLayout = defineAsyncComponent(() => import("@/layouts/modes/top/index.vue"));
const MixLayout = defineAsyncComponent(() => import("@/layouts/modes/mix/index.vue"));
const DoubleLayout = defineAsyncComponent(() => import("@/layouts/modes/double/index.vue"));
const Settings = defineAsyncComponent(() => import("./components/Settings/index.vue"));

/// Select the corresponding component based on the current layout mode
const currentLayoutComponent = computed(() => {
  const override = route.meta?.layout as LayoutMode | undefined;
  // 路由级覆盖同样遵守“双列布局在移动端退化为左侧布局”
  const layoutToUse =
    isMobile.value && override === LayoutMode.DOUBLE
      ? LayoutMode.LEFT
      : (override ?? currentLayout.value);
  switch (layoutToUse) {
    case LayoutMode.TOP:
      return TopLayout;
    case LayoutMode.MIX:
      return MixLayout;
    case LayoutMode.DOUBLE:
      return DoubleLayout;
    case LayoutMode.LEFT:
    default:
      return LeftLayout;
  }
});

/// Whether to show the settings panel
const isShowSettings = computed(() => defaultSettings.showSettings);

// 首次打开设置抽屉后才挂载 Settings，关闭后保留已加载实例避免重复加载
const hasOpenedSettings = ref(false);
watch(
  () => settingsStore.settingsVisible,
  (visible) => {
    if (visible) {
      hasOpenedSettings.value = true;
    }
  },
  { immediate: true }
);
</script>

<style lang="scss" scoped>
.layout-wrapper {
  width: 100%;
  height: 100%;
}
</style>
