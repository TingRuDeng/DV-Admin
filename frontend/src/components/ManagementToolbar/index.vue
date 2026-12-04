<template>
  <section class="ff-management-toolbar" aria-label="页面操作">
    <ProSearch
      ref="searchRef"
      :model="model"
      :form-attrs="formAttrs"
      :submit-text="submitText"
      :reset-text="resetText"
      @submit="emit('submit')"
      @reset="emit('reset')"
    >
      <slot />

      <template #actions="{ submit, reset }">
        <el-button type="primary" class="ff-button-primary" @click="submit">
          <template #icon><AppIcon name="search" :size="15" /></template>
          {{ submitText }}
        </el-button>
        <el-button class="ff-button-secondary" @click="reset">
          <template #icon><AppIcon name="refresh" :size="15" /></template>
          {{ resetText }}
        </el-button>

        <span
          v-if="$slots.actions || ($slots['overflow-actions'] && canShowOverflow)"
          class="ff-management-toolbar__divider"
          aria-hidden="true"
        />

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
import { computed, ref } from "vue";
import type { FormInstance, FormProps } from "element-plus";
import ProSearch from "@/components/ProSearch/index.vue";
import AppIcon from "@/components/AppIcon/index.vue";
import { hasPerm } from "@/utils/auth";

const props = withDefaults(
  defineProps<{
    model: Record<string, unknown>;
    formAttrs?: Partial<FormProps>;
    submitText?: string;
    resetText?: string;
    overflowText?: string;
    overflowPerms?: string | string[];
  }>(),
  {
    formAttrs: () => ({}),
    submitText: "搜索",
    resetText: "重置",
    overflowText: "更多",
    overflowPerms: "*:*:*",
  }
);

const emit = defineEmits<{
  submit: [];
  reset: [];
}>();

const searchRef = ref<InstanceType<typeof ProSearch> | null>(null);

// 溢出菜单的可见性以当前账号权限实时判断，避免仅在挂载时裁剪触发器。
const canShowOverflow = computed(() => {
  const perms = Array.isArray(props.overflowPerms) ? props.overflowPerms : [props.overflowPerms];
  if (perms.some((perm) => perm === "*:*" || perm === "*:*:*")) {
    return true;
  }
  return hasPerm(props.overflowPerms);
});

defineExpose({
  formRef: () => searchRef.value?.formRef,
  resetFields: () => searchRef.value?.resetFields(),
  clearValidate: () => searchRef.value?.clearValidate(),
  validate: (callback?: Parameters<FormInstance["validate"]>[0]) =>
    searchRef.value?.validate(callback),
});
</script>
