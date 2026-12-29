<template>
  <el-dropdown trigger="click">
    <button
      type="button"
      class="navbar-icon-button"
      :aria-label="notificationAriaLabel"
      :title="notificationAriaLabel"
      aria-haspopup="menu"
    >
      <el-badge v-if="noticeList.length > 0" :value="noticeList.length" :max="99">
        <AppIcon name="bell" :size="17" />
      </el-badge>

      <AppIcon v-else name="bell" :size="17" />
    </button>

    <template #dropdown>
      <div
        class="notification-panel p-5"
        :class="noticeList.length > 0 ? 'notification-panel--list' : 'notification-panel--empty'"
      >
        <template v-if="noticeList.length > 0">
          <div
            v-for="(item, index) in noticeList"
            :key="index"
            class="notification-panel__item py-3"
          >
            <div class="flex-y-center min-w-0">
              <NoticeOptionTag kind="type" :value="item.type" size="small" />
              <el-text
                size="small"
                class="notification-panel__title min-w-0 cursor-pointer !ml-2 !flex-1"
                truncated
                @click="handleReadNotice(item.id)"
              >
                {{ item.title }}
              </el-text>

              <div class="notification-panel__time flex-none text-xs text-gray">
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
          <div class="flex-center h-150px">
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
import ProDialog from "@/components/ProDialog/index.vue";
import SafeHtml from "@/components/SafeHtml/index.vue";
import NoticeAPI, { NoticePageVO, NoticeDetailVO } from "@/api/system/notice-api";
import router from "@/router";
import {
  useNoticeStream,
  type NoticeStreamPublishedPayload,
  type NoticeStreamRevokedPayload,
} from "@/composables/notice/useNoticeStream";
import { registerRealtimeConnection, unregisterRealtimeConnection } from "@/plugins/realtime";
import AppIcon from "@/components/AppIcon/index.vue";
import NoticeOptionTag from "@/views/system/notice/components/NoticeOptionTag.vue";
import { NOTICE_READ_EVENT } from "@/constants/notice-events";
import { AuthStorage } from "@/utils/auth";

const noticeList = ref<NoticePageVO[]>([]);
const noticeDialogVisible = ref(false);
const noticeDetail = ref<NoticeDetailVO | null>(null);
let isUnmounted = false;
let readRequestSeq = 0;
let listVersion = 0;
let snapshotRequestSeq = 0;
let pushSequence = 0;
let revokeSequence = 0;
const pushedNoticeSequence = new Map<string, number>();
const revokedNoticeSequence = new Map<string, number>();
const { t } = useI18n();

const notificationAriaLabel = computed(() =>
  noticeList.value.length > 0
    ? t("navbar.notificationsUnread", { count: noticeList.value.length })
    : t("navbar.notifications")
);

function handleNoticePublished(payload: NoticeStreamPublishedPayload) {
  if (isUnmounted) return;
  if (noticeList.value.some((notice) => notice.id === payload.id)) return;
  pushSequence += 1;
  pushedNoticeSequence.set(payload.id, pushSequence);
  noticeList.value.unshift({
    id: payload.id,
    title: payload.title,
    type: payload.type,
    publishTime: payload.publishTime,
  });
  ElNotification({
    title: "您收到一条新的通知消息！",
    message: payload.title ?? "",
    type: "success",
    position: "bottom-right",
  });
}

function handleNoticeRevoked(payload: NoticeStreamRevokedPayload) {
  if (isUnmounted) return;
  const index = noticeList.value.findIndex((notice) => notice.id === payload.id);
  if (index >= 0) {
    noticeList.value.splice(index, 1);
  }
  pushedNoticeSequence.delete(payload.id);
  revokeSequence += 1;
  revokedNoticeSequence.set(payload.id, revokeSequence);
}

/**
 * 获取我的通知公告
 */
async function featchMyNotice() {
  const requestSeq = ++snapshotRequestSeq;
  const version = listVersion;
  const pushMark = pushSequence;
  const revokeMark = revokeSequence;
  try {
    const data = await NoticeAPI.getMyNoticePage({ pageNum: 1, pageSize: 5, isRead: 0 });
    if (isUnmounted || requestSeq !== snapshotRequestSeq || version !== listVersion) return;
    const pushedDuringRequest = noticeList.value.filter(
      (notice) => (pushedNoticeSequence.get(notice.id) ?? 0) > pushMark
    );
    const merged: NoticePageVO[] = [];
    const seen = new Set<string>();
    for (const notice of pushedDuringRequest) {
      if (seen.has(notice.id)) continue;
      seen.add(notice.id);
      merged.push(notice);
    }
    for (const notice of data.list) {
      if (seen.has(notice.id)) continue;
      if ((revokedNoticeSequence.get(notice.id) ?? 0) > revokeMark) continue;
      seen.add(notice.id);
      merged.push(notice);
    }
    noticeList.value = merged;
  } catch {
    // 请求层已统一提示错误，这里静默收口，避免未处理拒绝并保持当前列表。
  }
}

const noticeStream = useNoticeStream({
  onPublished: handleNoticePublished,
  onRevoked: handleNoticeRevoked,
  onReconnect: featchMyNotice,
  onRetryExhausted: featchMyNotice,
});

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
      pushedNoticeSequence.delete(id);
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
    pushedNoticeSequence.clear();
    revokedNoticeSequence.clear();
    listVersion++;
  } catch {
    // 请求层已统一提示错误，失败时保留未读列表。
  }
}

// 我的通知页标记已读后同步移除/刷新顶栏未读
function handleNoticeReadEvent(event: Event) {
  if (isUnmounted) return;
  const detail = (event as CustomEvent<{ id?: string }>).detail;
  const id = detail?.id;
  if (id) {
    const index = noticeList.value.findIndex((notice) => notice.id === id);
    if (index >= 0) {
      noticeList.value.splice(index, 1);
      pushedNoticeSequence.delete(id);
      listVersion++;
    }
  }
  void featchMyNotice();
}

onMounted(() => {
  registerRealtimeConnection("noticeStream", noticeStream);
  window.addEventListener(NOTICE_READ_EVENT, handleNoticeReadEvent);
  // 未登录或令牌已失效时不发请求、不建流，避免 401 与无意义的实时连接重试
  if (!AuthStorage.getAccessToken()) return;
  featchMyNotice();
  noticeStream.start();
});

onBeforeUnmount(() => {
  isUnmounted = true;
  window.removeEventListener(NOTICE_READ_EVENT, handleNoticeReadEvent);
  noticeStream.stop();
  unregisterRealtimeConnection("noticeStream");
});
</script>

<style lang="scss" scoped>
// 通知面板随视口收缩，窄屏保留 16px 左右安全边距，避免 500px/350px 固定宽度横向溢出
.notification-panel {
  min-width: 0;
  max-width: calc(100vw - 32px);
}

.notification-panel--list {
  width: min(460px, calc(100vw - 48px));
}

.notification-panel--empty {
  width: min(320px, calc(100vw - 48px));
}

.notification-panel__item {
  width: 100%;
  min-width: 0;
}

.notification-panel__title {
  min-width: 0;
}

.notification-panel__time {
  margin-left: 8px;
  white-space: nowrap;
}
</style>
