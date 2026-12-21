<template>
  <div v-if="roles.length > 0" class="ff-user-role-tags">
    <el-tag
      v-for="role in visibleRoles"
      :key="role"
      size="small"
      type="info"
      effect="plain"
      class="ff-user-role-tags__item"
    >
      {{ role }}
    </el-tag>
    <el-tooltip v-if="hiddenCount > 0" :content="fullRoleNames" placement="top">
      <el-tag size="small" type="info" effect="plain" class="ff-user-role-tags__more">
        +{{ hiddenCount }}
      </el-tag>
    </el-tooltip>
  </div>
  <span v-else class="ff-user-role-tags__empty">—</span>
</template>

<script setup lang="ts">
defineOptions({
  name: "UserRoleTags",
});

const props = defineProps<{
  value?: string;
}>();

const roles = computed(() =>
  (props.value ?? "")
    .split(",")
    .map((role) => role.trim())
    .filter(Boolean)
);
const visibleRoles = computed(() => roles.value.slice(0, 2));
const hiddenCount = computed(() => Math.max(roles.value.length - 2, 0));
const fullRoleNames = computed(() => roles.value.join("、"));
</script>
