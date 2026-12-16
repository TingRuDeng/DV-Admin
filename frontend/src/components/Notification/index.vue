<template>
  <el-dropdown trigger="click">
    <button
      type="button"
      class="navbar-icon-button"
      :aria-label="notificationAriaLabel"
      aria-haspopup="menu"
    >
      <el-badge v-if="noticeList.length > 0" :value="noticeList.length" :max="99">
        <AppIcon name="bell" :size="17" />
      </el-badge>

      <AppIcon v-else name="bell" :size="17" />
    </button>

    <template #dropdown>
      <div class="p-5">
        <template v-if="noticeList.length > 0">
          <div v-for="(item, index) in noticeList" :key="index" class="w-500px py-3">
            <div class="flex-y-center">
              <NoticeOptionTag kind="type" :value="item.type" size="small" />
              <el-text
                size="small"
                class="w-200px cursor-pointer !ml-2 !flex-1"
                truncated
                @click="handleReadNotice(item.id)"
              >
                {{ item.title }}
              </el-text>

              <div class="text-xs text-gray">
                {{ item.publishTime }}
              </div>
            </div>
          </div>
          <el-divider />
          <div class="flex-x-between">
            <el-link type="primary" underline="never" @click="handleViewMoreNotice">
              <span class="text-xs">查看更多</span>
              <AppIcon name="arrow-right" :size="14" />
            </el-link>
            <el-link
              v-if="noticeList.length > 0"
              type="primary"
              underline="never"
              @click="handleMarkAllAsRead"
            >
              <span class="text-xs">全部已读</span>
            </el-link>
          </div>
        </template>
        <template v-else>
          <div class="flex-center h-150px w-350px">
            <el-empty :image-size="50" description="暂无消息" />
          </div>
        </template>
      </div>
    </template>
  </el-dropdown>

  <ProDialog
    v-model="noticeDialogVisible"
    :title="noticeDetail?.title ?? '通知详情'"
    width="min(800px, calc(100vw - 32px))"
    class="notification-detail"
    :show-footer="false"
  >
    <div v-if="noticeDetail" class="p-x-20px">
      <div class="flex-y-center mb-16px text-13px text-color-secondary">
        <span class="flex-y-center">
          <AppIcon name="user" :size="14" />
          {{ noticeDetail.publisherName }}
        </span>
        <span class="ml-2 flex-y-center">
          <AppIcon name="activity" :size="14" />
          {{ noticeDetail.publishTime }}
        </span>
      </div>

      <div class="max-h-60vh pt-16px mb-24px overflow-y-auto border-t border-solid border-color">
        <SafeHtml :content="noticeDetail.content" />
      </div>
    </div>
  </ProDialog>
</template>

<script setup lang="ts">
import type { IMessage } from "@stomp/stompjs";

import ProDialog from "@/components/ProDialog/index.vue";
import SafeHtml from "@/components/SafeHtml/index.vue";
import NoticeAPI, { NoticePageVO, NoticeDetailVO } from "@/api/system/notice-api";
import router from "@/router";
import { useStomp } from "@/composables/websocket/useStomp";
import AppIcon from "@/components/AppIcon/index.vue";
import NoticeOptionTag from "@/views/system/notice/components/NoticeOptionTag.vue";

interface NotificationMessagePayload {
  id: string;
  title?: string;
  type?: NoticePageVO["type"];
  publishTime?: NoticePageVO["publishTime"];
}

const noticeList = ref<NoticePageVO[]>([]);
const noticeDialogVisible = ref(false);
const noticeDetail = ref<NoticeDetailVO | null>(null);
let isUnmounted = false;
let readRequestSeq = 0;
let listVersion = 0;
const { t } = useI18n();

const notificationAriaLabel = computed(() =>
  noticeList.value.length > 0
    ? t("navbar.notificationsUnread", { count: noticeList.value.length })
    : t("navbar.notifications")
);

const { subscribe, unsubscribe, isConnected } = useStomp();

watch(
  () => isConnected.value,
  (connected) => {
    if (connected) {
      subscribe("/user/queue/message", (message: IMessage) => {
        const data = parseNotificationMessage(message);
        const id = data.id;
        if (!noticeList.value.some((notice) => notice.id === id)) {
          noticeList.value.unshift({
            id,
            title: data.title,
            type: data.type,
            publishTime: data.publishTime,
          });

          ElNotification({
            title: "您收到一条新的通知消息！",
            message: data.title ?? "",
            type: "success",
            position: "bottom-right",
          });
        }
      });
    }
  }
);

function parseNotificationMessage(message: IMessage): NotificationMessagePayload {
  const data: unknown = JSON.parse(message.body);
  return toNotificationMessagePayload(data);
}

function toNotificationMessagePayload(data: unknown): NotificationMessagePayload {
  if (!isNotificationMessageRecord(data)) {
    throw new Error("通知消息格式错误");
  }

  return {
    id: String(data.id),
    title: normalizeOptionalString(data.title),
    type: normalizeNoticeType(data.type),
    publishTime: normalizePublishTime(data.publishTime),
  };
}

function isNotificationMessageRecord(
  data: unknown
): data is Record<string, unknown> & { id: string | number } {
  return isRecord(data) && (typeof data.id === "string" || typeof data.id === "number");
}

function isRecord(data: unknown): data is Record<string, unknown> {
  return typeof data === "object" && data !== null;
}

function normalizeOptionalString(value: unknown): string | undefined {
  return typeof value === "string" ? value : undefined;
}

function normalizeNoticeType(value: unknown): NoticePageVO["type"] {
  return typeof value === "number" ? value : undefined;
}

function normalizePublishTime(value: unknown): NoticePageVO["publishTime"] {
  if (typeof value === "string" || value instanceof Date) {
    return value;
  }
  return undefined;
}

/**
 * 获取我的通知公告
 */
async function featchMyNotice() {
  const version = listVersion;
  try {
    const data = await NoticeAPI.getMyNoticePage({ pageNum: 1, pageSize: 5, isRead: 0 });
    if (isUnmounted || version !== listVersion) return;
    noticeList.value = data.list;
  } catch {
    // 请求层已统一提示错误，这里静默收口，避免未处理拒绝并保持当前列表。
  }
}

// 阅读通知公告
async function handleReadNotice(id: string) {
  const requestSeq = ++readRequestSeq;
  try {
    const data = await NoticeAPI.getDetail(id);
    if (isUnmounted || requestSeq !== readRequestSeq) return;
    noticeDialogVisible.value = true;
    noticeDetail.value = data;
    // 标记为已读
    const index = noticeList.value.findIndex((notice) => notice.id === id);
    if (index >= 0) {
      noticeList.value.splice(index, 1);
      listVersion++;
    }
  } catch {
    // 请求层已统一提示错误，失败时不打开弹窗、不移除通知。
  }
}

// 查看更多
function handleViewMoreNotice() {
  router.push({ name: "MyNotice" });
}

// 全部已读
async function handleMarkAllAsRead() {
  try {
    await NoticeAPI.readAll();
    if (isUnmounted) return;
    noticeList.value = [];
    listVersion++;
  } catch {
    // 请求层已统一提示错误，失败时保留未读列表。
  }
}

onMounted(() => {
  featchMyNotice();
});

onBeforeUnmount(() => {
  isUnmounted = true;
  unsubscribe("/user/queue/message");
});
</script>

<style lang="scss" scoped></style>
