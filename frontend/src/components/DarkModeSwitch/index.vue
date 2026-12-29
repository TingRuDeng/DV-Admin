<template>
  <el-dropdown trigger="click" @command="handleDarkChange">
    <button
      type="button"
      class="navbar-icon-button"
      :aria-label="t(settingsStore.theme === ThemeMode.DARK ? 'login.light' : 'login.dark')"
      :title="t(settingsStore.theme === ThemeMode.DARK ? 'login.light' : 'login.dark')"
    >
      <AppIcon :name="settingsStore.theme === ThemeMode.DARK ? 'moon' : 'sun'" :size="19" />
    </button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item
          v-for="item in theneList"
          :key="item.value"
          :command="item.value"
          :disabled="settingsStore.theme === item.value"
        >
          <AppIcon :name="item.icon" :size="16" />
          {{ item.label }}
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>
<script setup lang="ts">
import { useSettingsStore } from "@/store";
import { ThemeMode } from "@/enums";
import AppIcon from "@/components/AppIcon/index.vue";

const { t } = useI18n();
const settingsStore = useSettingsStore();

// 语言切换后标签需要重新求值，不能在模块初始化时把译文固化成常量
const theneList = computed(() => [
  { label: t("login.light"), value: ThemeMode.LIGHT, icon: "sun" },
  { label: t("login.dark"), value: ThemeMode.DARK, icon: "moon" },
]);

const handleDarkChange = (theme: ThemeMode) => {
  settingsStore.updateTheme(theme);
};
</script>
