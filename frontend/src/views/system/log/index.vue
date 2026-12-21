<template>
  <PageShell class="ff-management-page ff-log-page">
    <ManagementToolbar
      ref="queryFormRef"
      :model="queryParams"
      @submit="handleQuery"
      @reset="handleResetQuery"
    >
      <el-form-item prop="operation" label="关键字" class="mb-0">
        <el-input
          v-model="queryParams.operation"
          placeholder="日志内容"
          clearable
          @keyup.enter="handleQuery"
        >
          <template #prefix><AppIcon name="search" :size="15" /></template>
        </el-input>
      </el-form-item>

      <el-form-item prop="username" label="操作人" class="mb-0">
        <el-input
          v-model="queryParams.username"
          placeholder="姓名/用户名"
          clearable
          @keyup.enter="handleQuery"
        >
          <template v-if="hasFilterValue(queryParams.username)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">操作人</span>
          </template>
        </el-input>
      </el-form-item>

      <el-form-item prop="requestId" label="请求 ID" class="mb-0">
        <el-input
          v-model="queryParams.requestId"
          placeholder="完整请求 ID"
          maxlength="64"
          clearable
          @keyup.enter="handleQuery"
        >
          <template v-if="hasFilterValue(queryParams.requestId)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">请求 ID</span>
          </template>
        </el-input>
      </el-form-item>

      <el-form-item prop="status" label="执行状态" class="mb-0">
        <el-select
          v-model="queryParams.status"
          class="ff-management-toolbar__select"
          placeholder="执行状态"
          clearable
        >
          <template v-if="hasFilterValue(queryParams.status)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">状态</span>
          </template>
          <el-option label="成功" :value="1" />
          <el-option label="失败" :value="0" />
        </el-select>
      </el-form-item>

      <el-form-item
        v-show="advancedFiltersExpanded"
        prop="objectType"
        label="对象类型"
        class="mb-0"
      >
        <el-input
          v-model="queryParams.objectType"
          placeholder="如 system.users"
          maxlength="100"
          clearable
          @keyup.enter="handleQuery"
        >
          <template v-if="hasFilterValue(queryParams.objectType)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">对象类型</span>
          </template>
        </el-input>
      </el-form-item>

      <el-form-item v-show="advancedFiltersExpanded" prop="objectId" label="对象 ID" class="mb-0">
        <el-input
          v-model="queryParams.objectId"
          placeholder="完整对象 ID"
          maxlength="255"
          clearable
          @keyup.enter="handleQuery"
        >
          <template v-if="hasFilterValue(queryParams.objectId)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">对象 ID</span>
          </template>
        </el-input>
      </el-form-item>

      <el-form-item v-show="advancedFiltersExpanded" prop="method" label="请求方法" class="mb-0">
        <el-select
          v-model="queryParams.method"
          class="ff-management-toolbar__select"
          placeholder="请求方法"
          clearable
        >
          <template v-if="hasFilterValue(queryParams.method)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">方法</span>
          </template>
          <el-option v-for="method in HTTP_METHODS" :key="method" :label="method" :value="method" />
        </el-select>
      </el-form-item>

      <el-form-item
        v-show="advancedFiltersExpanded"
        prop="createTime"
        label="操作时间"
        class="mb-0"
      >
        <el-date-picker
          v-model="queryParams.createTime"
          :editable="false"
          type="daterange"
          range-separator="~"
          start-placeholder="开始时间"
          end-placeholder="截止时间"
          value-format="YYYY-MM-DD"
          style="width: 200px"
        />
      </el-form-item>

      <template #actions>
        <el-button class="ff-button-secondary" @click="toggleAdvancedFilters">
          <template #icon>
            <AppIcon
              name="chevron-down"
              :size="14"
              class="ff-log-filter-toggle__icon"
              :class="{ 'is-expanded': advancedFiltersExpanded }"
            />
          </template>
          {{ advancedFiltersExpanded ? "收起筛选" : advancedFilterLabel }}
        </el-button>
      </template>
    </ManagementToolbar>

    <section class="ff-management-data">
      <ProTable ref="tableRef" title="操作日志" :request="requestTableData" :params="queryParams">
        <template #actions>
          <ColumnSelector
            :all-columns="LOG_COLUMNS"
            :visible-columns="visibleColumns"
            @update:visible-columns="(v) => (visibleColumns = v)"
            @reset="resetColumns"
          />
        </template>

        <el-table-column
          v-if="isVisible('createdAt')"
          label="操作时间"
          prop="createdAt"
          width="168"
        >
          <template #default="{ row }">
            <span class="ff-management-code ff-log-timestamp">
              {{ formatLogTimestamp(row.createdAt) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="isVisible('username')"
          label="操作人"
          width="120"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            {{ row.name || row.username || "—" }}
          </template>
        </el-table-column>
        <el-table-column v-if="isVisible('method')" label="请求方法" prop="method" width="84">
          <template #default="{ row }">
            <span class="ff-management-code">{{ row.method || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="isVisible('objectType')"
          label="对象类型"
          prop="objectType"
          width="150"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <span class="ff-management-code">{{ row.objectType || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="isVisible('objectId')"
          label="对象 ID"
          prop="objectId"
          width="150"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <span class="ff-management-code">{{ row.objectId || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isVisible('status')" label="执行状态" prop="status" width="88">
          <template #default="{ row }">
            <el-tag
              :type="row.status === 1 ? 'success' : 'danger'"
              effect="light"
              class="ff-status-tag ff-management-status"
              :class="row.status === 1 ? 'success' : 'danger'"
            >
              {{ row.status === 1 ? "成功" : "失败" }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column
          v-if="isVisible('responseStatus')"
          label="响应码"
          prop="responseStatus"
          width="80"
          align="center"
        />
        <el-table-column
          v-if="isVisible('operation')"
          label="日志内容"
          prop="operation"
          min-width="220"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <span>{{ formatLogOperation(row) }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="isVisible('path')"
          label="请求路径"
          prop="path"
          min-width="220"
          show-overflow-tooltip
        />
        <el-table-column v-if="isVisible('ip')" label="IP 地址" prop="ip" width="124" />
        <el-table-column v-if="isVisible('browser')" label="浏览器" prop="browser" width="150" />
        <el-table-column
          v-if="isVisible('os')"
          label="终端系统"
          prop="os"
          width="200"
          show-overflow-tooltip
        />
        <el-table-column
          v-if="isVisible('executionTime')"
          label="执行时间(ms)"
          prop="executionTime"
          width="118"
          align="right"
        >
          <template #default="{ row }">
            <span class="ff-management-code">{{ row.executionTime ?? "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" fixed="right" width="80" align="right">
          <template #default="{ row }">
            <div class="ff-management-row-actions">
              <el-button type="primary" link size="small" @click="openDetailDialog(row.id)">
                查看
              </el-button>
            </div>
          </template>
        </el-table-column>

        <template #empty>
          <div class="ff-table-empty">
            <AppIcon name="scroll-text" :size="36" class="ff-table-empty__icon" />
            <p class="ff-table-empty__text">当前没有操作日志记录</p>
          </div>
        </template>
      </ProTable>
    </section>

    <LogDetailDialog ref="logDetailDialogRef" />
  </PageShell>
</template>

<script setup lang="ts">
defineOptions({
  name: "Log",
  inheritAttrs: false,
});

import LogAPI, { LogPageQuery, LogPageVO } from "@/api/system/log-api";
import ColumnSelector from "@/components/ColumnSelector/index.vue";
import type { ColumnDef } from "@/components/ColumnSelector/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { useColumnVisibility } from "@/composables/useColumnVisibility";
import { createPageRequest } from "@/utils/pro-table-request";
import { hasFilterValue } from "@/utils/filter-value";
import LogDetailDialog from "./components/LogDetailDialog.vue";
import { formatLogOperation, formatLogTimestamp } from "./log-detail-utils";

const LOG_COLUMNS: ColumnDef[] = [
  { key: "createdAt", label: "操作时间" },
  { key: "username", label: "操作人" },
  { key: "method", label: "请求方法" },
  { key: "objectType", label: "对象类型" },
  { key: "objectId", label: "对象 ID" },
  { key: "status", label: "执行状态" },
  { key: "responseStatus", label: "响应码" },
  { key: "operation", label: "日志内容" },
  { key: "path", label: "请求路径" },
  { key: "ip", label: "IP 地址" },
  { key: "browser", label: "浏览器" },
  { key: "os", label: "终端系统" },
  { key: "executionTime", label: "执行时间(ms)" },
];

const LOG_DEFAULT_VISIBLE_COLUMNS = [
  "createdAt",
  "username",
  "method",
  "operation",
  "status",
  "responseStatus",
  "ip",
  "executionTime",
];

const LOG_DEFAULT_HIDDEN_COLUMNS = LOG_COLUMNS.map((column) => column.key).filter(
  (key) => !LOG_DEFAULT_VISIBLE_COLUMNS.includes(key)
);

const {
  visibleColumns,
  isVisible,
  reset: resetColumns,
} = useColumnVisibility(
  "sys-log:columns",
  LOG_COLUMNS.map((column) => column.key),
  LOG_DEFAULT_HIDDEN_COLUMNS
);

const HTTP_METHODS = ["GET", "POST", "PUT", "PATCH", "DELETE"] as const;

interface LogPageRequestParams extends PageQuery {
  operation?: string;
  username?: string;
  requestId?: string;
  objectType?: string;
  objectId?: string;
  method?: string;
  status?: number;
  createTime?: [string, string];
}

const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);
const logDetailDialogRef = ref<InstanceType<typeof LogDetailDialog> | null>(null);
const advancedFiltersExpanded = ref(false);

const queryParams = reactive<Omit<LogPageRequestParams, "pageNum" | "pageSize">>({
  operation: "",
  username: "",
  requestId: "",
  objectType: "",
  objectId: "",
  method: undefined,
  status: undefined,
  createTime: undefined,
});

const advancedFilterCount = computed(
  () =>
    [
      queryParams.objectType,
      queryParams.objectId,
      queryParams.method,
      queryParams.createTime,
    ].filter(Boolean).length
);

const advancedFilterLabel = computed(() =>
  advancedFilterCount.value > 0 ? `展开筛选 (${advancedFilterCount.value})` : "展开筛选"
);

/** 切换高级筛选字段的可见性。 */
function toggleAdvancedFilters() {
  advancedFiltersExpanded.value = !advancedFiltersExpanded.value;
}

/** 将页面筛选状态转换为双后端日志分页接口契约。 */
function buildLogPageQuery(params: LogPageRequestParams): LogPageQuery {
  const {
    createTime,
    method,
    objectId,
    objectType,
    operation,
    pageNum,
    pageSize,
    requestId,
    status,
    username,
  } = params;
  return {
    pageNum,
    pageSize,
    operation: operation || undefined,
    username: username || undefined,
    requestId: requestId?.trim() || undefined,
    objectType: objectType?.trim() || undefined,
    objectId: objectId?.trim() || undefined,
    method: method || undefined,
    status,
    startTime: toDateTimeStart(createTime?.[0]),
    endTime: toDateTimeEnd(createTime?.[1]),
  };
}

/** 将日期转换为后端可解析的当天开始时间。 */
function toDateTimeStart(date?: string) {
  return date ? `${date}T00:00:00` : undefined;
}

/** 将日期转换为后端可解析的当天结束时间。 */
function toDateTimeEnd(date?: string) {
  return date ? `${date}T23:59:59` : undefined;
}

const requestTableData = createPageRequest<LogPageRequestParams, LogPageVO>((params) =>
  LogAPI.getPage(buildLogPageQuery(params))
);

/** 查询（重置页码后获取数据） */
function handleQuery() {
  tableRef.value?.reload(true);
}

/** 重置查询，折叠状态下也清空全部 8 个筛选字段。 */
function handleResetQuery() {
  queryFormRef.value?.resetFields();
  queryParams.operation = "";
  queryParams.username = "";
  queryParams.requestId = "";
  queryParams.objectType = "";
  queryParams.objectId = "";
  queryParams.method = undefined;
  queryParams.status = undefined;
  queryParams.createTime = undefined;
  tableRef.value?.reload(true);
}

/** 打开日志详情。 */
async function openDetailDialog(id: number) {
  await logDetailDialogRef.value?.open(id);
}
</script>
