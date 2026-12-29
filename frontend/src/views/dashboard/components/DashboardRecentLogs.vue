<template>
  <section class="dashboard-recent-logs" aria-labelledby="dashboard-recent-logs-title">
    <header class="dashboard-recent-logs__header">
      <h2 id="dashboard-recent-logs-title" class="dashboard-section__title">最近操作</h2>
      <button
        v-if="canNavigateToLogs"
        type="button"
        class="dashboard-recent-logs__all"
        @click="emit('navigate', '/system/log')"
      >
        全部日志
      </button>
    </header>

    <div v-if="loading" class="dashboard-recent-logs__skeleton" aria-hidden="true">
      <span class="dashboard-recent-logs__skeleton-bar" />
      <span class="dashboard-recent-logs__skeleton-bar" />
      <span class="dashboard-recent-logs__skeleton-bar" />
    </div>

    <ul v-else-if="visibleLogs.length" class="dashboard-recent-logs__list">
      <li v-for="log in visibleLogs" :key="log.id" class="dashboard-recent-log">
        <div class="dashboard-recent-log__body">
          <span class="dashboard-recent-log__operation" :title="formatLogOperation(log)">
            {{ formatLogOperation(log) }}
          </span>
          <span class="dashboard-recent-log__meta">
            <span v-if="log.username || log.name">{{ log.username || log.name }}</span>
            <span class="dashboard-recent-log__time">{{ formatLogTimestamp(log.createdAt) }}</span>
          </span>
        </div>
        <el-tag
          effect="light"
          class="ff-status-tag dashboard-recent-log__status"
          :class="log.status === 1 ? 'success' : 'danger'"
        >
          {{ log.status === 1 ? "成功" : "失败" }}
        </el-tag>
      </li>
    </ul>

    <p v-else class="dashboard-recent-logs__empty">最近没有操作记录</p>
  </section>
</template>

<script setup lang="ts">
import type { LogPageVO } from "@/api/system/log-api";
import { formatLogOperation, formatLogTimestamp } from "@/views/system/log/log-detail-utils";

const props = withDefaults(
  defineProps<{
    logs: LogPageVO[];
    loading?: boolean;
    canNavigateToLogs?: boolean;
  }>(),
  { loading: false, canNavigateToLogs: true }
);

const emit = defineEmits<{
  navigate: [path: string];
}>();

const visibleLogs = computed(() => props.logs.slice(0, 5));
</script>
