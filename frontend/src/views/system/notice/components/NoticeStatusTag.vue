<template>
  <template v-if="statusMeta">
    <el-tag
      v-if="kind === 'target'"
      effect="light"
      class="ff-type-tag"
      :class="{ 'ff-type-tag--primary': value === 1 }"
    >
      {{ statusMeta.label }}
    </el-tag>
    <el-tag
      v-else
      :type="statusMeta.type"
      effect="light"
      class="ff-status-tag"
      :class="[statusMeta.className, 'ff-management-status']"
    >
      {{ statusMeta.label }}
    </el-tag>
  </template>
</template>

<script setup lang="ts">
defineOptions({
  name: "NoticeStatusTag",
});

type NoticeStatusKind = "target" | "publish";
type NoticeStatusTagType = "success" | "warning" | "info";

interface NoticeStatusMeta {
  label: string;
  type: NoticeStatusTagType;
  className: string;
}

const STATUS_META_MAP: Record<NoticeStatusKind, Record<number, NoticeStatusMeta>> = {
  target: {
    1: { label: "全体", type: "info", className: "primary" },
    2: { label: "指定", type: "info", className: "default" },
  },
  publish: {
    [-1]: { label: "已撤回", type: "warning", className: "warning" },
    0: { label: "未发布", type: "info", className: "info" },
    1: { label: "已发布", type: "success", className: "success" },
  },
};

const props = defineProps<{
  kind: NoticeStatusKind;
  value?: number;
}>();

// 根据状态类型和值生成标签元信息，未知值不渲染标签。
const statusMeta = computed(() => {
  if (typeof props.value !== "number") {
    return undefined;
  }

  return STATUS_META_MAP[props.kind][props.value];
});
</script>
