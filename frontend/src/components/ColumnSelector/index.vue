<template>
  <el-popover placement="bottom-end" :width="160" trigger="click">
    <template #reference>
      <el-tooltip content="列设置" placement="top">
        <button
          type="button"
          class="ff-column-selector-btn"
          :aria-label="t('table.columnSettings')"
        >
          <AppIcon name="columns" :size="15" />
        </button>
      </el-tooltip>
    </template>
    <div class="ff-column-selector">
      <div class="ff-column-selector__header">
        <span>{{ t("table.columnSettings") }}</span>
        <el-link type="primary" underline="never" @click="emit('reset')">
          {{ t("common.reset") }}
        </el-link>
      </div>
      <el-checkbox-group v-model="innerVisible" class="ff-column-selector__list">
        <el-checkbox
          v-for="col in allColumns"
          :key="col.key"
          :value="col.key"
          :disabled="col.required"
          class="ff-column-selector__item"
        >
          {{ col.label }}
        </el-checkbox>
      </el-checkbox-group>
    </div>
  </el-popover>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";

export interface ColumnDef {
  key: string;
  label: string;
  required?: boolean;
}

const props = defineProps<{
  allColumns: ColumnDef[];
  visibleColumns: string[];
}>();

const emit = defineEmits<{
  "update:visibleColumns": [value: string[]];
  reset: [];
}>();

const { t } = useI18n();

const innerVisible = computed({
  get: () => props.visibleColumns,
  set: (val) => emit("update:visibleColumns", val),
});
</script>

<style lang="scss" scoped>
.ff-column-selector-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  color: var(--ff-color-text-secondary);
  cursor: pointer;
  background-color: var(--ff-control-surface);
  border: 1px solid var(--ff-line-strong);
  border-radius: var(--ff-radius-chip);
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.05);
  transition:
    color var(--ff-duration-fast) ease,
    background-color var(--ff-duration-fast) ease,
    border-color var(--ff-duration-fast) ease;

  &:hover {
    color: var(--el-color-primary);
    background-color: color-mix(in srgb, var(--el-color-primary) 8%, var(--ff-control-surface));
    border-color: color-mix(in srgb, var(--el-color-primary) 35%, transparent);
  }

  &:focus-visible {
    outline: 2px solid var(--el-color-primary-light-5);
    outline-offset: 2px;
  }
}

.ff-column-selector {
  &__header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 8px;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--ff-color-text-secondary);
  }

  &__list {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  &__item {
    width: 100%;
    height: 32px;
    margin: 0;
    font-size: 0.85rem;
  }
}
</style>
