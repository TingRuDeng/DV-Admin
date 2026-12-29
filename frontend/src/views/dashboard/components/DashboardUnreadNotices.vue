<template>
  <section class="dashboard-notices" aria-labelledby="dashboard-notices-title">
    <header class="dashboard-notices__header">
      <div class="dashboard-notices__heading">
        <h2 id="dashboard-notices-title" class="dashboard-section__title">待读通知</h2>
        <span class="dashboard-notices__badge">{{ localUnreadTotal }}</span>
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
        <button
          type="button"
          class="dashboard-notice"
          :disabled="readingId === notice.id"
          @click="handleReadNotice(notice)"
        >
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

    <NoticeDetailDialog ref="noticeDetailDialogRef" />
  </section>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import NoticeAPI, { type NoticePageVO } from "@/api/system/notice-api";
import { NOTICE_READ_EVENT } from "@/constants/notice-events";
import NoticeDetailDialog from "@/views/system/notice/components/NoticeDetailDialog.vue";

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
  read: [id: string];
}>();

const localNotices = ref<NoticePageVO[]>([]);
const localUnreadTotal = ref<number | string>(props.unreadTotal);
const readingId = ref("");
const noticeDetailDialogRef = ref<InstanceType<typeof NoticeDetailDialog> | null>(null);

watch(
  () => [props.notices, props.unreadTotal] as const,
  ([notices, total]) => {
    localNotices.value = [...notices];
    localUnreadTotal.value = total;
  },
  { immediate: true }
);

const visibleNotices = computed(() => localNotices.value.slice(0, 5));

function decrementUnreadTotal(total: number | string) {
  const numeric = typeof total === "number" ? total : Number(total);
  if (!Number.isFinite(numeric)) return total;
  return Math.max(0, numeric - 1);
}

async function handleReadNotice(notice: NoticePageVO) {
  const id = notice.id;
  if (!id || readingId.value) return;
  readingId.value = id;
  try {
    const detail = await NoticeAPI.getDetail(id);
    noticeDetailDialogRef.value?.openDetail(detail);
    localNotices.value = localNotices.value.filter((item) => item.id !== id);
    localUnreadTotal.value = decrementUnreadTotal(localUnreadTotal.value);
    window.dispatchEvent(new CustomEvent(NOTICE_READ_EVENT, { detail: { id } }));
    emit("read", id);
  } catch {
    // 请求层已统一提示错误，失败时保留未读状态
  } finally {
    readingId.value = "";
  }
}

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
