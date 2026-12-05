<template>
  <!-- 一级菜单图标：二级子菜单不渲染图标 -->
  <AppIcon v-if="showIcon" :name="iconName" :weight="weight" class="menu-icon" :size="16" />
  <!-- 菜单标题 -->
  <span v-if="title" class="menu-title">{{ translateRouteTitle(title) }}</span>
</template>

<script setup lang="ts">
import { translateRouteTitle } from "@/utils/i18n";
import AppIcon from "@/components/AppIcon/index.vue";
import type { AppIconWeight } from "@/components/AppIcon/icon-map";
import { normalizeMenuIconName } from "@/components/AppIcon/icon-map";

const props = withDefaults(
  defineProps<{
    icon?: string;
    title?: string;
    showIcon?: boolean;
    weight?: AppIconWeight;
  }>(),
  {
    showIcon: true,
    weight: "regular",
  }
);

const iconName = computed(() => normalizeMenuIconName(props.icon));
</script>

<style lang="scss" scoped>
.menu-icon {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  margin-right: 10px;
  color: currentcolor;
}

:global(.el-menu--collapse) .menu-icon {
  width: 18px;
  height: 18px;
  margin-right: 0;
}
</style>
