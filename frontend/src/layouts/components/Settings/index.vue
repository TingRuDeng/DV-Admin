<template>
  <ProDrawer
    v-model="drawerVisible"
    size="380"
    :title="t('settings.project')"
    :drawer-attrs="{ beforeClose: handleCloseDrawer }"
    class="settings-drawer"
  >
    <div class="settings-content">
      <ThemeSection ref="themeSectionRef" />
      <InterfaceSection ref="interfaceSectionRef" />
      <LayoutSection />
    </div>

    <template #footer>
      <SettingsActions
        :copy-loading="copyLoading"
        :reset-loading="resetLoading"
        @copy="handleCopySettings"
        @reset="handleResetSettings"
      />
    </template>
  </ProDrawer>
</template>

<script setup lang="ts">
import ProDrawer from "@/components/ProDrawer/index.vue";
import { useSettingsStore } from "@/store";
import InterfaceSection from "./InterfaceSection.vue";
import LayoutSection from "./LayoutSection.vue";
import SettingsActions from "./SettingsActions.vue";
import ThemeSection from "./ThemeSection.vue";

const { t } = useI18n();

const settingsStore = useSettingsStore();
const copyLoading = ref(false);
const resetLoading = ref(false);
const themeSectionRef = ref<InstanceType<typeof ThemeSection> | null>(null);
const interfaceSectionRef = ref<InstanceType<typeof InterfaceSection> | null>(null);

const drawerVisible = computed({
  get: () => settingsStore.settingsVisible,
  set: (value) => (settingsStore.settingsVisible = value),
});

/**
 * 复制当前配置
 */
const handleCopySettings = async () => {
  try {
    copyLoading.value = true;

    // 生成配置代码
    const configCode = generateSettingsCode();

    // 复制到剪贴板
    await navigator.clipboard.writeText(configCode);

    // 显示成功消息
    ElMessage.success({
      message: t("settings.copySuccess"),
      duration: 3000,
    });
  } catch {
    ElMessage.error("复制配置失败");
  } finally {
    copyLoading.value = false;
  }
};

/**
 * 重置为默认配置
 */
const handleResetSettings = async () => {
  resetLoading.value = true;

  try {
    settingsStore.resetSettings();
    syncSectionState();

    ElMessage.success(t("settings.resetSuccess"));
  } catch {
    ElMessage.error("重置配置失败");
  } finally {
    resetLoading.value = false;
  }
};

function syncSectionState() {
  themeSectionRef.value?.syncLocalState();
  interfaceSectionRef.value?.syncLocalState();
}

/**
 * 生成配置代码字符串
 */
const generateSettingsCode = (): string => {
  const settings = {
    title: "import.meta.env.VITE_APP_TITLE || pkg.name",
    version: "pkg.version",
    showSettings: true,
    showTagsView: settingsStore.showTagsView,
    sidebarPeek: settingsStore.sidebarPeek,
    showAppLogo: settingsStore.showAppLogo,
    layout: `LayoutMode.${settingsStore.layout.toUpperCase()}`,
    theme: `ThemeMode.${settingsStore.theme.toUpperCase()}`,
    size: "ComponentSize.DEFAULT",
    density: "UiDensity.COMPACT",
    language: "LanguageEnum.ZH_CN",
    themeColor: `"${settingsStore.themeColor}"`,
    showWatermark: settingsStore.showWatermark,
    watermarkContent: "pkg.name",
    sidebarColorScheme: `SidebarColor.${settingsStore.sidebarColorScheme.toUpperCase().replace("-", "_")}`,
  };

  return `const defaultSettings: AppSettings = {
  title: ${settings.title},
  version: ${settings.version},
  showSettings: ${settings.showSettings},
  showTagsView: ${settings.showTagsView},
  sidebarPeek: ${settings.sidebarPeek},
  showAppLogo: ${settings.showAppLogo},
  layout: ${settings.layout},
  theme: ${settings.theme},
  size: ${settings.size},
  density: ${settings.density},
  language: ${settings.language},
  themeColor: ${settings.themeColor},
  showWatermark: ${settings.showWatermark},
  watermarkContent: ${settings.watermarkContent},
  sidebarColorScheme: ${settings.sidebarColorScheme},
};`;
};

/**
 * 关闭抽屉前的回调
 */
const handleCloseDrawer = () => {
  settingsStore.settingsVisible = false;
};
</script>

<style lang="scss" scoped>
/* 设置抽屉样式 */
/* 设置抽屉样式：el-drawer 被 Teleport 到 body，没有父级 scoped 属性，必须用全局选择器命中 */
:global(.settings-drawer .el-drawer__body) {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 0;
  overflow: hidden;
}

// ProDrawer 在插槽外包了一层 v-loading 容器，必须一并撑开，.settings-content 的 flex: 1 才会生效
:global(.settings-drawer .el-drawer__body > div) {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

/* 设置内容区域 */
.settings-content {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 22px;
  min-height: 0;
  padding: 18px 20px 24px;
  overflow-y: auto;
}
</style>
