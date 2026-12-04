<template>
  <section class="dashboard-notices" aria-labelledby="dashboard-notices-title">
    <header class="dashboard-notices__header">
      <div class="dashboard-notices__heading">
        <h2 id="dashboard-notices-title" class="dashboard-section__title">待读通知</h2>
        <span class="dashboard-notices__badge">{{ unreadTotal }}</span>
      </div>
      <el-button text class="dashboard-notices__all" @click="emit('navigate', '/my-notice')">
        全部通知
        <AppIcon name="arrow-up-right" :size="14" />
      </el-button>
    </header>

    <div v-if="loading" class="dashboard-notices__skeleton" aria-hidden="true">
      <span v-for="index in 3" :key="index" class="dashboard-notices__skeleton-bar" />
    </div>

    <ul v-else-if="visibleNotices.length" class="dashboard-notices__list">
      <li v-for="notice in visibleNotices" :key="notice.id">
        <button type="button" class="dashboard-notice" @click="emit('navigate', '/my-notice')">
          <span class="dashboard-notice__dot" aria-hidden="true" />
          <span class="dashboard-notice__body">
            <span class="dashboard-notice__title">{{ notice.title || "未命名通知" }}</span>
            <span class="dashboard-notice__meta">
              {{ notice.publisherName || "系统" }} · {{ formatTime(notice.publishTime) }}
            </span>
          </span>
        </button>
      </li>
    </ul>

    <p v-else class="dashboard-notices__empty">当前没有未读通知</p>
  </section>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import type { NoticePageVO } from "@/api/system/notice-api";

const props = withDefaults(
  defineProps<{
    notices: NoticePageVO[];
    loading?: boolean;
    unreadTotal: number | string;
  }>(),
  {
    loading: false,
  }
);

const emit = defineEmits<{
  navigate: [path: string];
}>();

const visibleNotices = computed(() => props.notices.slice(0, 5));

function formatTime(value: NoticePageVO["publishTime"]): string {
  if (!value) return "刚刚";
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}
</script>
