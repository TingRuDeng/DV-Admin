<template>
  <el-tag
    v-if="option"
    :type="kind === 'level' ? option.tagType : undefined"
    effect="light"
    :size="size"
    :class="tagClass"
  >
    {{ option.label }}
  </el-tag>
  <el-tag v-else effect="light" :size="size" :class="fallbackClass">
    {{ value === undefined || value === null ? "-" : String(value) }}
  </el-tag>
</template>

<script setup lang="ts">
import { getNoticeOption, type NoticeOptionKind } from "@/constants/notice-options";

defineOptions({ name: "NoticeOptionTag" });

const props = withDefaults(
  defineProps<{
    kind: NoticeOptionKind;
    value?: string | number;
    size?: "default" | "large" | "small";
  }>(),
  { size: "default" }
);

const option = computed(() => getNoticeOption(props.kind, props.value));

const levelClassMap: Record<string, string> = {
  L: "info",
  M: "warning",
  H: "danger",
};

// 通知类型用中性的分类标签；只有安全/新闻等重要分类使用柔和主色底。
const tagClass = computed(() => {
  if (props.kind === "level") {
    return ["ff-status-tag", levelClassMap[String(option.value?.value)] ?? "info"];
  }

  const typeValue = Number(option.value?.value);
  return ["ff-type-tag", { "ff-type-tag--primary": typeValue === 3 || typeValue === 5 }];
});

const fallbackClass = computed(() =>
  props.kind === "level" ? ["ff-status-tag", "info"] : ["ff-type-tag", "ff-type-tag--muted"]
);
</script>
