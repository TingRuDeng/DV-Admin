<template>
  <section class="ff-management-toolbar" aria-label="页面操作">
    <ProSearch
      ref="searchRef"
      :model="model"
      :form-attrs="formAttrs"
      :submit-text="submitText"
      :reset-text="resetText"
      :show-actions="hasTrailingActions"
      @submit="emit('submit')"
      @reset="emit('reset')"
    >
      <slot />

      <!-- 查询动作区仅保留重置，筛选变更由 ProTable 自动触发 -->
      <el-form-item class="ff-management-toolbar__query-actions">
        <el-button
          class="ff-button-secondary ff-management-toolbar__reset"
          :disabled="isResetDisabled"
          @click="resetSearch"
        >
          <template #icon><AppIcon name="refresh" :size="15" /></template>
          {{ resetText }}
        </el-button>
      </el-form-item>

      <!-- 页面级动作与更多下拉作为右对齐组贴在工具栏最右侧 -->
      <template #actions>
        <span class="ff-management-toolbar__divider" aria-hidden="true" />

        <slot name="actions" />

        <span
          v-if="$slots['overflow-actions'] && canShowOverflow"
          class="ff-management-toolbar__overflow"
        >
          <el-dropdown
            trigger="click"
            placement="bottom-end"
            popper-class="ff-management-overflow-popper"
          >
            <el-button class="ff-button-secondary ff-management-toolbar__overflow-trigger">
              <template #icon><AppIcon name="more" :size="15" /></template>
              {{ overflowText }}
            </el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <slot name="overflow-actions" />
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </span>
      </template>
    </ProSearch>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useSlots } from "vue";
import type { FormInstance, FormProps } from "element-plus";
import ProSearch from "@/components/ProSearch/index.vue";
import AppIcon from "@/components/AppIcon/index.vue";
import { hasPerm } from "@/utils/auth";
import { hasActiveFilterValues } from "./filter-state";

const props = withDefaults(
  defineProps<{
    model: Record<string, unknown>;
    formAttrs?: Partial<FormProps>;
    submitText?: string;
    resetText?: string;
    overflowText?: string;
    overflowPerms?: string | string[];
    resetDisabled?: boolean;
  }>(),
  {
    formAttrs: () => ({}),
    submitText: "搜索",
    resetText: "重置",
    overflowText: "更多",
    overflowPerms: "*:*:*",
    resetDisabled: undefined,
  }
);

const emit = defineEmits<{
  submit: [];
  reset: [];
}>();

const slots = useSlots();

const searchRef = ref<InstanceType<typeof ProSearch> | null>(null);

// 溢出菜单的可见性以当前账号权限实时判断，避免仅在挂载时裁剪触发器。
const canShowOverflow = computed(() => {
  const perms = Array.isArray(props.overflowPerms) ? props.overflowPerms : [props.overflowPerms];
  if (perms.some((perm) => perm === "*:*" || perm === "*:*:*")) {
    return true;
  }
  return hasPerm(props.overflowPerms);
});

// 只有存在页面动作或可见的溢出菜单时才渲染右对齐组和分隔线；
// 无动作页面（如“我的通知”）让搜索/重置直接收在筛选项右侧。
const hasTrailingActions = computed(
  () => Boolean(slots.actions) || (Boolean(slots["overflow-actions"]) && canShowOverflow.value)
);

const isResetDisabled = computed(() => {
  if (typeof props.resetDisabled === "boolean") {
    return props.resetDisabled;
  }
  return !hasActiveFilterValues(props.model);
});

function resetSearch() {
  if (isResetDisabled.value) {
    return;
  }
  searchRef.value?.resetFields();
  emit("reset");
}

defineExpose({
  formRef: () => searchRef.value?.formRef,
  resetFields: () => searchRef.value?.resetFields(),
  clearValidate: () => searchRef.value?.clearValidate(),
  validate: (callback?: Parameters<FormInstance["validate"]>[0]) =>
    searchRef.value?.validate(callback),
});
</script>
