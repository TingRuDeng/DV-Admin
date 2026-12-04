<template>
  <div class="icons-container">
    <div class="icons-toolbar">
      <el-input v-model="filterText" placeholder="搜索 AppIcon" clearable class="icons-search" />
      <el-tabs v-model="activeTab" @tab-click="handleTabClick">
        <el-tab-pane
          v-for="category in APP_ICON_CATEGORIES"
          :key="category.key"
          :label="category.label"
          :name="category.key"
        />
      </el-tabs>
    </div>

    <div v-if="filteredIcons.length" class="grid">
      <copy-button v-for="icon in filteredIcons" :key="icon" :text="generateIconCode(icon)">
        <el-tooltip effect="dark" :content="generateIconCode(icon)" placement="top">
          <div class="icon-item">
            <AppIcon :name="icon" :size="22" />
            <span>{{ icon }}</span>
          </div>
        </el-tooltip>
      </copy-button>
    </div>
    <p v-else class="icons-empty">暂无匹配图标</p>
  </div>
</template>

<script setup lang="ts">
import type { TabPaneName, TabsPaneContext } from "element-plus";
import AppIcon from "@/components/AppIcon/index.vue";
import { APP_ICON_CATEGORIES } from "@/components/AppIcon/icon-map";

defineOptions({
  name: "Icons",
  inheritAttrs: false,
});

const activeTab = ref<TabPaneName>("all");
const filterText = ref("");

const filteredIcons = computed(() => {
  const query = filterText.value.trim().toLowerCase();
  const category =
    APP_ICON_CATEGORIES.find((item) => item.key === activeTab.value) ?? APP_ICON_CATEGORIES[0];
  return category.icons.filter((icon) => icon.includes(query));
});

function handleTabClick(tabPane: TabsPaneContext) {
  const tabName = tabPane.props.name;
  if (tabName === undefined) {
    throw new Error("图标分类缺少 name");
  }
  activeTab.value = tabName;
}

function generateIconCode(symbol: string) {
  return `<AppIcon name="${symbol}" />`;
}
</script>

<style lang="scss" scoped>
.icons-container {
  padding: 16px 20px 24px;
  overflow: hidden;
}

.icons-toolbar {
  display: grid;
  gap: 8px;
  margin-bottom: 16px;
}

.icons-search {
  max-width: 280px;
}

.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(112px, 1fr));
  gap: 8px;
}

.icon-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: center;
  justify-content: center;
  min-height: 76px;
  padding: 10px;
  font-size: 12px;
  color: var(--ff-color-text-secondary);
  text-align: center;
  cursor: pointer;
  background: var(--ff-color-bg-panel);
  border: 1px solid var(--ff-line);
  border-radius: var(--ff-radius-control);
  transition:
    color var(--ff-duration-fast) var(--ff-ease-standard),
    background-color var(--ff-duration-fast) var(--ff-ease-standard),
    border-color var(--ff-duration-fast) var(--ff-ease-standard);

  &:hover {
    color: var(--ff-color-text-primary);
    background: var(--ff-color-bg-panel-strong);
    border-color: var(--ff-line-strong);
  }

  span {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.icons-empty {
  padding: 32px 0;
  margin: 0;
  font-size: 13px;
  color: var(--ff-color-text-secondary);
  text-align: center;
}
</style>
