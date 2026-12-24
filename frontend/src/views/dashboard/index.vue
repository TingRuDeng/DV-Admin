<template>
  <PageShell class="dashboard-page">
    <DashboardHero
      :name="displayName"
      :avatar="userStore.userInfo.avatar"
      :current-time="currentTime"
      :date-text="dateText"
    />

    <section
      class="dashboard-metrics"
      :class="{ 'dashboard-metrics--single': !canQueryLogs }"
      aria-label="工作空间概览"
    >
      <template v-if="canQueryLogs">
        <DashboardMetricCard
          label="今日操作"
          :value="stats?.todayCount ?? '-'"
          icon="scroll-text"
          accent="blue"
          :loading="statsLoading"
        />
        <DashboardMetricCard
          label="本周操作"
          :value="stats?.weekCount ?? '-'"
          icon="chart-bar"
          accent="neutral"
          :loading="statsLoading"
        />
        <DashboardMetricCard
          label="异常请求"
          :value="stats?.failCount ?? '-'"
          icon="circle-alert"
          accent="danger"
          :loading="statsLoading"
        />
      </template>
      <DashboardMetricCard
        label="未读通知"
        :value="unreadCount"
        icon="notification"
        accent="coral"
        :loading="noticeLoading"
      />
    </section>

    <div class="dashboard-workbench">
      <div class="dashboard-workbench__main">
        <DashboardQuickActions :items="quickActions" @navigate="handleNavigate" />
        <DashboardRecentPages :recent-pages="recentPages" @navigate="handleNavigate" />
        <DashboardRecentLogs
          v-if="canQueryLogs"
          :logs="recentLogs"
          :loading="recentLogsLoading"
          @navigate="handleNavigate"
        />
      </div>

      <DashboardUnreadNotices
        :notices="unreadNotices"
        :loading="noticeLoading"
        :unread-total="unreadCount"
        @navigate="handleNavigate"
      />
    </div>
  </PageShell>
</template>

<script setup lang="ts">
import type { RouteRecordRaw } from "vue-router";
import { useRouter } from "vue-router";
import PageShell from "@/components/PageShell/index.vue";
import { useLayoutMenu } from "@/composables/layout/useLayoutMenu";
import { useUserStore } from "@/store/modules/user-store";
import { useTagsViewStore } from "@/store/modules/tags-view-store";
import { translateRouteTitle } from "@/utils/i18n";
import { hasAppIcon, normalizeMenuIconName } from "@/components/AppIcon/icon-map";
import { hasPerm } from "@/utils/auth";
import LogAPI, { type LogPageVO } from "@/api/system/log-api";
import NoticeAPI, { type NoticePageVO } from "@/api/system/notice-api";
import DashboardHero from "./components/DashboardHero.vue";
import DashboardMetricCard from "./components/DashboardMetricCard.vue";
import DashboardQuickActions, {
  type DashboardQuickAction,
} from "./components/DashboardQuickActions.vue";
import DashboardRecentLogs from "./components/DashboardRecentLogs.vue";
import DashboardRecentPages from "./components/DashboardRecentPages.vue";
import DashboardUnreadNotices from "./components/DashboardUnreadNotices.vue";

defineOptions({
  name: "Dashboard",
  inheritAttrs: false,
});

const router = useRouter();
const userStore = useUserStore();
const { routes } = useLayoutMenu();
const now = useNow({ interval: 1000 });
const currentTime = useDateFormat(now, "HH:mm");
const dateText = useDateFormat(now, "YYYY-MM-DD");

const displayName = computed(
  () => userStore.userInfo.name || userStore.userInfo.username || "Admin"
);

// 访问统计
const stats = ref<import("@/api/system/log-api").LogVisitStats | null>(null);
const statsLoading = ref(false);
const canQueryLogs = computed(() => hasPerm("system:logs:query"));

// 未读通知
const unreadCount = ref<number | string>("-");
const unreadNotices = ref<NoticePageVO[]>([]);
const noticeLoading = ref(false);

// 最近操作
const recentLogs = ref<LogPageVO[]>([]);
const recentLogsLoading = ref(false);

async function loadStats() {
  if (!canQueryLogs.value) return;

  statsLoading.value = true;
  try {
    stats.value = await LogAPI.getVisitStats();
  } catch {
    // 请求拦截器负责统一提示错误，这里保持统计区可独立结束 loading
  } finally {
    statsLoading.value = false;
  }
}

async function loadUnreadNotices() {
  noticeLoading.value = true;
  try {
    const result = await NoticeAPI.getMyNoticePage({ pageNum: 1, pageSize: 5, isRead: 0 });
    unreadCount.value = result.total;
    unreadNotices.value = result.list ?? [];
  } catch {
    // 未读通知失败不阻塞统计和最近操作的独立加载
  } finally {
    noticeLoading.value = false;
  }
}

async function loadRecentLogs() {
  if (!canQueryLogs.value) return;

  recentLogsLoading.value = true;
  try {
    const result = await LogAPI.getPage({ pageNum: 1, pageSize: 6 });
    recentLogs.value = result.list ?? [];
  } catch {
    // 最近操作失败保持空列表，不影响统计与通知区
  } finally {
    recentLogsLoading.value = false;
  }
}

onMounted(() => {
  // 三组请求各自维护 loading，任一慢请求不拖住其他区域
  void loadStats();
  void loadUnreadNotices();
  void loadRecentLogs();
});

function joinRoutePath(parentPath: string, path: string) {
  const joined = `${parentPath}/${path}`.replace(/\/+/g, "/");
  return joined.startsWith("/") ? joined : `/${joined}`;
}

function collectQuickActions(routeRecords: RouteRecordRaw[], parentPath = "") {
  const result: DashboardQuickAction[] = [];

  routeRecords.forEach((route) => {
    const meta = route.meta ?? {};
    const fullPath = joinRoutePath(parentPath, route.path);
    const children = route.children ?? [];

    if (children.length > 0) {
      result.push(...collectQuickActions(children, fullPath));
      return;
    }

    if (meta.hidden || fullPath === "/dashboard" || !meta.title) return;

    result.push({
      title: translateRouteTitle(String(meta.title)) ?? String(meta.title),
      path: fullPath,
      icon: typeof meta.icon === "string" ? normalizeMenuIconName(meta.icon) : "menu",
    });
  });

  return result.slice(0, 8);
}

const quickActions = computed(() => collectQuickActions(routes.value));

// 最近访问：从页签历史里取，排除首页，最多 6 条，最近的在前
const tagsViewStore = useTagsViewStore();
const recentPages = computed<DashboardQuickAction[]>(() =>
  [...tagsViewStore.visitedViews]
    .filter((tag) => tag.path !== "/dashboard" && !tag.affix)
    .reverse()
    .slice(0, 6)
    .map((tag) => {
      const rawIcon = typeof tag.icon === "string" ? tag.icon : "";
      const icon = rawIcon ? normalizeMenuIconName(rawIcon) : "clock";
      return {
        title: translateRouteTitle(tag.title ?? "") || tag.title || "",
        path: tag.path,
        icon: hasAppIcon(icon) ? icon : "clock",
      };
    })
);

function handleNavigate(path: string) {
  void router.push(path);
}
</script>
