<template>
  <ProDialog
    v-model="dialogVisible"
    title="操作日志详情"
    width="min(860px, calc(100vw - 32px))"
    :loading="loading"
    :show-footer="false"
    append-to-body
    class="ff-log-detail-dialog"
    @close="close"
  >
    <template v-if="currentLog">
      <el-alert
        v-if="currentLog.status === 0"
        title="操作执行失败"
        :description="currentLog.errorMsg || `请求返回 HTTP ${currentLog.responseStatus}`"
        type="error"
        :closable="false"
        show-icon
        class="mb-4"
      />

      <el-descriptions :column="1" border>
        <el-descriptions-item label="操作时间">
          {{ currentLog.createdAt || "-" }}
        </el-descriptions-item>
        <el-descriptions-item label="操作人">
          {{ currentLog.name || currentLog.username || "-" }}
          <span v-if="currentLog.name && currentLog.username">（{{ currentLog.username }}）</span>
        </el-descriptions-item>
        <el-descriptions-item label="执行状态">
          <el-tag :type="currentLog.status === 1 ? 'success' : 'danger'" effect="light">
            {{ currentLog.status === 1 ? "成功" : "失败" }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="请求信息">
          <span class="font-mono">{{ currentLog.method }} {{ currentLog.path }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="请求 ID">
          <span class="font-mono">{{ currentLog.requestId || "-" }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="关联对象类型">
          <span class="font-mono">{{ currentLog.objectType || "-" }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="关联对象 ID">
          <span class="font-mono">{{ currentLog.objectId || "-" }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="响应码">
          {{ currentLog.responseStatus || "-" }}
        </el-descriptions-item>
        <el-descriptions-item label="执行时间">
          {{ currentLog.executionTime }} ms
        </el-descriptions-item>
        <el-descriptions-item label="来源终端">
          {{ currentLog.ip || "-" }} / {{ currentLog.browser || "-" }} / {{ currentLog.os || "-" }}
        </el-descriptions-item>
        <el-descriptions-item label="日志内容">
          {{ currentLog.operation || "-" }}
        </el-descriptions-item>
        <el-descriptions-item label="查询参数">
          <pre class="ff-log-detail-payload">{{ formatLogPayload(currentLog.queryParams) }}</pre>
        </el-descriptions-item>
        <el-descriptions-item label="请求上下文">
          <pre class="ff-log-detail-payload">{{ formatLogPayload(currentLog.requestContext) }}</pre>
        </el-descriptions-item>
        <el-descriptions-item label="请求体">
          <pre class="ff-log-detail-payload">{{ formatLogPayload(currentLog.requestBody) }}</pre>
        </el-descriptions-item>
        <el-descriptions-item label="响应体">
          <pre class="ff-log-detail-payload">{{ formatLogPayload(currentLog.responseBody) }}</pre>
        </el-descriptions-item>
        <el-descriptions-item label="错误摘要">
          <pre class="ff-log-detail-payload">{{ currentLog.errorMsg || "-" }}</pre>
        </el-descriptions-item>
      </el-descriptions>
    </template>
  </ProDialog>
</template>

<script setup lang="ts">
import type { LogPageVO } from "@/api/system/log-api";
import LogAPI from "@/api/system/log-api";
import ProDialog from "@/components/ProDialog/index.vue";
import { formatLogPayload } from "../log-detail-utils";

const dialogVisible = ref(false);
const loading = ref(false);
const currentLog = ref<LogPageVO | null>(null);
// 每次打开/关闭递增，迟到的响应不得误关新弹窗或写错详情
let loadSeq = 0;

function close() {
  loadSeq += 1;
  dialogVisible.value = false;
  loading.value = false;
  currentLog.value = null;
}

async function open(id: number) {
  const seq = ++loadSeq;
  dialogVisible.value = true;
  loading.value = true;
  try {
    const detail = await LogAPI.getDetail(id);
    if (seq !== loadSeq || !dialogVisible.value) return;
    currentLog.value = detail;
  } catch {
    if (seq !== loadSeq) return;
    close();
  } finally {
    if (seq === loadSeq) {
      loading.value = false;
    }
  }
}

defineExpose({
  open,
});
</script>

<style scoped>
.ff-log-detail-payload {
  max-height: 240px;
  margin: 0;
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  line-height: 1.5;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
