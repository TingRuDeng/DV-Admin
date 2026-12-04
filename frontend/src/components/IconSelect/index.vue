<template>
  <div ref="iconSelectRef" :style="{ width: props.width }">
    <el-popover :visible="popoverVisible" :width="props.width" placement="bottom-end">
      <template #reference>
        <div @click="popoverVisible = !popoverVisible">
          <slot>
            <el-input v-model="selectedIcon" readonly placeholder="点击选择图标" class="reference">
              <template #prepend>
                <AppIcon
                  v-if="hasPreviewIcon"
                  :name="selectedIconName"
                  :size="16"
                  class="icon-select__preview"
                />
                <AppIcon v-else name="search" :size="15" class="icon-select__placeholder" />
              </template>
              <template #suffix>
                <AppIcon
                  v-if="selectedIcon"
                  name="close"
                  :size="14"
                  class="icon-select__clear"
                  @click.stop="clearSelectedIcon"
                />
                <AppIcon
                  name="chevron-down"
                  :size="15"
                  class="icon-select__arrow"
                  :style="{ transform: popoverVisible ? 'rotate(180deg)' : 'rotate(0)' }"
                />
              </template>
            </el-input>
          </slot>
        </div>
      </template>

      <div ref="popoverContentRef" class="icon-select__panel">
        <el-input
          v-model="filterText"
          placeholder="搜索图标"
          clearable
          class="icon-select__search"
        />

        <el-tabs v-model="activeTab" @tab-click="handleTabClick">
          <el-tab-pane
            v-for="category in APP_ICON_CATEGORIES"
            :key="category.key"
            :label="category.label"
            :name="category.key"
          />
        </el-tabs>

        <el-scrollbar height="300px">
          <div v-if="filteredIcons.length" class="icon-grid">
            <button
              v-for="icon in filteredIcons"
              :key="icon"
              type="button"
              class="icon-grid-item"
              :class="{ 'is-active': isActiveIcon(icon) }"
              :title="icon"
              :aria-label="icon"
              @click="selectIcon(icon)"
            >
              <AppIcon :name="icon" :size="18" />
            </button>
          </div>
          <p v-else class="icon-select__empty">暂无匹配图标</p>
        </el-scrollbar>
      </div>
    </el-popover>
  </div>
</template>

<script setup lang="ts">
import type { TabPaneName, TabsPaneContext } from "element-plus";
import AppIcon from "@/components/AppIcon/index.vue";
import {
  APP_ICON_CATEGORIES,
  hasAppIcon,
  normalizeMenuIconName,
  resolveAppIcon,
} from "@/components/AppIcon/icon-map";

const props = defineProps({
  modelValue: {
    type: String,
    default: "",
  },
  width: {
    type: String,
    default: "500px",
  },
});

const iconSelectRef = ref();
const popoverContentRef = ref();
const popoverVisible = ref(false);
const activeTab = ref<TabPaneName>("all");
const filterText = ref("");

const selectedIcon = defineModel("modelValue", {
  type: String,
  required: true,
  default: "",
});

const selectedIconName = computed(() => normalizeMenuIconName(selectedIcon.value));
const hasPreviewIcon = computed(
  () => Boolean(selectedIcon.value) && hasAppIcon(selectedIconName.value)
);

const filteredIcons = computed(() => {
  const query = filterText.value.trim().toLowerCase();
  const category =
    APP_ICON_CATEGORIES.find((item) => item.key === activeTab.value) ?? APP_ICON_CATEGORIES[0];

  return category.icons.filter((icon) => icon.includes(query));
});

function handleTabClick(tabPane: TabsPaneContext) {
  activeTab.value = getTabPaneName(tabPane);
}

function getTabPaneName(tabPane: TabsPaneContext): TabPaneName {
  const tabName = tabPane.props.name;
  if (tabName === undefined) {
    throw new Error("IconSelect 标签页缺少 name");
  }
  return tabName;
}

function isActiveIcon(icon: string) {
  return hasPreviewIcon.value && resolveAppIcon(selectedIconName.value) === resolveAppIcon(icon);
}

function selectIcon(icon: string) {
  selectedIcon.value = icon;
  popoverVisible.value = false;
}

onClickOutside(iconSelectRef, () => (popoverVisible.value = false), {
  ignore: [popoverContentRef],
});

/**
 * 清空已选图标
 */
function clearSelectedIcon() {
  selectedIcon.value = "";
}
</script>

<style scoped lang="scss">
.reference :deep(.el-input__wrapper),
.reference :deep(.el-input__inner) {
  cursor: pointer;
}

.icon-select__preview,
.icon-select__placeholder {
  color: var(--ff-color-text-secondary);
}

.icon-select__clear {
  margin-right: 6px;
  color: var(--ff-color-text-dim);
  cursor: pointer;
  transition: color var(--ff-duration-fast) var(--ff-ease-standard);

  &:hover {
    color: var(--ff-danger);
  }
}

.icon-select__arrow {
  color: var(--ff-color-text-secondary);
  transition: transform var(--ff-duration-base) var(--ff-ease-standard);
}

.icon-select__panel {
  min-width: 0;
}

.icon-select__search {
  margin-bottom: 8px;
}

.icon-select__empty {
  padding: 28px 0;
  margin: 0;
  font-size: 13px;
  color: var(--ff-color-text-secondary);
  text-align: center;
}

.icon-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(38px, 1fr));
  gap: 6px;
}

.icon-grid-item {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  aspect-ratio: 1;
  padding: 0;
  color: var(--ff-color-text-regular);
  cursor: pointer;
  background: transparent;
  border: 1px solid var(--ff-line);
  border-radius: var(--ff-radius-control);
  transition:
    color var(--ff-duration-fast) var(--ff-ease-standard),
    background-color var(--ff-duration-fast) var(--ff-ease-standard),
    border-color var(--ff-duration-fast) var(--ff-ease-standard);

  &:hover {
    background: var(--ff-hover);
  }

  &.is-active {
    color: var(--ff-accent);
    background: var(--ff-shell-active);
    border-color: var(--ff-iri-b);
  }

  &:focus-visible {
    outline: 2px solid var(--ff-iri-b);
    outline-offset: 2px;
  }
}
</style>
