<template>
  <!-- 界面密度 -->
  <el-tooltip :content="t('sizeSelect.tooltip')" effect="dark" placement="bottom">
    <el-dropdown trigger="click" @command="handleDensityChange">
      <button type="button" class="navbar-icon-button" :aria-label="t('sizeSelect.tooltip')">
        <AppIcon name="sliders-horizontal" :size="18" />
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            v-for="item of densityOptions"
            :key="item.value"
            :disabled="appStore.density === item.value"
            :command="item.value"
          >
            {{ item.label }}
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </el-tooltip>
</template>

<script setup lang="ts">
import { UiDensity } from "@/enums/settings/density-enum";
import { useAppStore } from "@/store/modules/app-store";
import AppIcon from "@/components/AppIcon/index.vue";

const { t } = useI18n();
const densityOptions = computed(() => {
  return [
    { label: t("sizeSelect.compact"), value: UiDensity.COMPACT },
    { label: t("sizeSelect.comfortable"), value: UiDensity.COMFORTABLE },
  ];
});

const appStore = useAppStore();
function handleDensityChange(density: string) {
  appStore.changeDensity(density);
  ElMessage.success(t("sizeSelect.message.success"));
}
</script>
