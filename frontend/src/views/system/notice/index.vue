<template>
  <PageShell class="ff-management-page ff-notice-page">
    <ManagementToolbar
      ref="queryFormRef"
      :model="queryParams"
      @submit="handleQuery"
      @reset="handleResetQuery"
    >
      <el-form-item label="标题" prop="title" class="mb-0">
        <el-input
          v-model="queryParams.title"
          class="ff-management-toolbar__keyword"
          placeholder="通知标题"
          clearable
          @keyup.enter="handleQuery"
        >
          <template #prefix><AppIcon name="search" :size="15" /></template>
        </el-input>
      </el-form-item>

      <el-form-item label="发布状态" prop="publishStatus" class="mb-0">
        <el-select
          v-model="queryParams.publishStatus"
          class="ff-management-toolbar__select"
          clearable
          placeholder="发布状态"
        >
          <template v-if="hasFilterValue(queryParams.publishStatus)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">状态</span>
          </template>
          <el-option :value="0" label="未发布" />
          <el-option :value="1" label="已发布" />
          <el-option :value="-1" label="已撤回" />
        </el-select>
      </el-form-item>

      <template #actions>
        <el-button
          v-hasPerm="['system:notices:add']"
          type="primary"
          class="ff-button-primary"
          @click="handleOpenDialog()"
        >
          <template #icon><AppIcon name="plus" :size="15" /></template>
          新增通知
        </el-button>
        <el-button
          v-hasPerm="['system:notices:delete']"
          type="danger"
          plain
          :loading="loading"
          :disabled="selectIds.length === 0 || loading"
          class="ff-button-danger"
          @click="handleDelete()"
        >
          <template #icon><AppIcon name="trash" :size="15" /></template>
          批量删除
        </el-button>
      </template>
    </ManagementToolbar>

    <section class="ff-management-data">
      <ProTable
        ref="tableRef"
        title="通知公告"
        :request="requestTableData"
        :params="queryParams"
        @selection-change="handleSelectionChange"
      >
        <template #default>
          <el-table-column type="selection" width="48" align="center" />
          <el-table-column type="index" label="序号" width="56" align="center" />
          <el-table-column label="通知标题" prop="title" min-width="160">
            <template #default="scope">
              <el-button
                type="primary"
                link
                class="ff-management-code-link"
                :title="scope.row.title"
                @click="openDetailDialog(scope.row.id)"
              >
                {{ scope.row.title }}
              </el-button>
            </template>
          </el-table-column>
          <el-table-column align="center" label="通知类型" width="104">
            <template #default="scope">
              <NoticeOptionTag kind="type" :value="scope.row.type" />
            </template>
          </el-table-column>
          <el-table-column align="left" label="发布人" prop="publisherName" width="96" />
          <el-table-column label="通知等级" width="84">
            <template #default="scope">
              <NoticeOptionTag kind="level" :value="scope.row.level" />
            </template>
          </el-table-column>
          <el-table-column label="通告目标" prop="targetType" width="96">
            <template #default="scope">
              <NoticeStatusTag kind="target" :value="scope.row.targetType" />
            </template>
          </el-table-column>
          <el-table-column label="发布状态" width="92">
            <template #default="scope">
              <NoticeStatusTag kind="publish" :value="scope.row.publishStatus" />
            </template>
          </el-table-column>
          <el-table-column label="操作时间" width="210">
            <template #default="scope">
              <div class="flex items-center gap-1 text-sm">
                <span class="text-[var(--ff-color-text-secondary)]">创建：</span>
                <span class="ff-management-code">{{ scope.row.createTime || "—" }}</span>
              </div>

              <div v-if="scope.row.publishStatus === 1" class="flex items-center gap-1 text-sm">
                <span class="text-[var(--ff-color-text-secondary)]">发布：</span>
                <span class="ff-management-code">{{ scope.row.publishTime || "—" }}</span>
              </div>
              <div
                v-else-if="scope.row.publishStatus === -1"
                class="flex items-center gap-1 text-sm"
              >
                <span class="text-[var(--ff-color-text-secondary)]">撤回：</span>
                <span class="ff-management-code">{{ scope.row.revokeTime || "—" }}</span>
              </div>
            </template>
          </el-table-column>
          <el-table-column align="right" fixed="right" label="操作" width="206">
            <template #default="scope">
              <div class="ff-management-row-actions">
                <el-button type="primary" link size="small" @click="openDetailDialog(scope.row.id)">
                  查看
                </el-button>
                <el-button
                  v-if="scope.row.publishStatus != 1"
                  v-hasPerm="['system:notices:publish']"
                  type="primary"
                  link
                  size="small"
                  :disabled="loading"
                  @click="handlePublish(scope.row)"
                >
                  发布
                </el-button>
                <el-button
                  v-if="scope.row.publishStatus == 1"
                  v-hasPerm="['system:notices:revoke']"
                  type="primary"
                  link
                  size="small"
                  :disabled="loading"
                  @click="handleRevoke(scope.row)"
                >
                  撤回
                </el-button>
                <el-button
                  v-if="scope.row.publishStatus != 1"
                  v-hasPerm="['system:notices:edit']"
                  type="primary"
                  link
                  size="small"
                  @click="handleOpenDialog(scope.row.id)"
                >
                  编辑
                </el-button>
                <el-button
                  v-if="scope.row.publishStatus != 1"
                  v-hasPerm="['system:notices:delete']"
                  type="danger"
                  link
                  size="small"
                  :loading="loading"
                  :disabled="loading"
                  @click="handleDelete(scope.row)"
                >
                  删除
                </el-button>
              </div>
            </template>
          </el-table-column>
        </template>

        <template #empty>
          <div class="ff-table-empty">
            <AppIcon name="megaphone" :size="36" class="ff-table-empty__icon" />
            <p class="ff-table-empty__text">当前没有通知公告记录</p>
          </div>
        </template>
      </ProTable>
    </section>

    <NoticeFormDrawer ref="noticeFormDrawerRef" @success="handleQuery" />

    <NoticeDetailDialog ref="noticeDetailDialogRef" />

    <BatchDeleteResultDialog
      ref="batchDeleteResultDialogRef"
      :retry-action="NoticeAPI.retryBatchDelete"
      @changed="handleQuery"
    />
  </PageShell>
</template>

<script setup lang="ts">
defineOptions({
  name: "Notice",
  inheritAttrs: false,
});

import BatchDeleteResultDialog from "@/components/BatchDeleteResultDialog/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import NoticeOptionTag from "./components/NoticeOptionTag.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { createPageRequest } from "@/utils/pro-table-request";
import { hasFilterValue } from "@/utils/filter-value";
import { runExclusive } from "@/utils/exclusive-action";
import { createLogger } from "@/utils/logger";
import type { BatchDeleteResult } from "@/api/system/batch-delete";
import NoticeAPI, { NoticePageQuery, NoticePageVO } from "@/api/system/notice-api";
import NoticeDetailDialog from "./components/NoticeDetailDialog.vue";
import NoticeFormDrawer from "./components/NoticeFormDrawer.vue";
import NoticeStatusTag from "./components/NoticeStatusTag.vue";

const noticeBatchDeleteLogger = createLogger("NoticeBatchDelete");
const noticeActionLogger = createLogger("NoticeAction");
const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const noticeDetailDialogRef = ref<InstanceType<typeof NoticeDetailDialog> | null>(null);
const noticeFormDrawerRef = ref<InstanceType<typeof NoticeFormDrawer> | null>(null);
const batchDeleteResultDialogRef = ref<InstanceType<typeof BatchDeleteResultDialog> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);

const loading = ref(false);
const selectIds = ref<string[]>([]);

const queryParams = reactive<Omit<NoticePageQuery, "pageNum" | "pageSize">>({});

// 查询通知公告
function handleQuery() {
  tableRef.value?.reload(true);
}

const requestTableData = createPageRequest<NoticePageQuery, NoticePageVO>(NoticeAPI.getPage);

// 重置查询
function handleResetQuery() {
  queryFormRef.value?.resetFields();
  tableRef.value?.reload(true);
}

// 行复选框选中项变化
function handleSelectionChange(selection: NoticePageVO[]) {
  selectIds.value = selection.map((item) => item.id).filter((id): id is string => Boolean(id));
}

async function handleOpenDialog(id?: string) {
  if (id) {
    await noticeFormDrawerRef.value?.openEdit(id);
    return;
  }

  await noticeFormDrawerRef.value?.openCreate();
}

// 发布通知公告：确认框与请求共用互斥状态，避免连点弹出多个确认框或重复提交
function handlePublish(row: NoticePageVO) {
  const id = row.id;
  if (!id) return;

  void runExclusive(loading, async () => {
    try {
      await ElMessageBox.confirm(
        `确认发布通知「${row.title ?? id}」？发布后将即时推送给目标用户。`,
        "提示",
        {
          confirmButtonText: "确定",
          cancelButtonText: "取消",
          type: "warning",
        }
      );
    } catch {
      return;
    }

    try {
      await NoticeAPI.publish(id);
      ElMessage.success("发布成功");
      tableRef.value?.reload(true);
    } catch (error: unknown) {
      noticeActionLogger.error("发布通知失败:", error);
    }
  });
}

// 撤回通知公告：确认框与请求共用互斥状态，避免连点弹出多个确认框或重复提交
function handleRevoke(row: NoticePageVO) {
  const id = row.id;
  if (!id) return;

  void runExclusive(loading, async () => {
    try {
      await ElMessageBox.confirm(`确认撤回通知「${row.title ?? id}」？`, "提示", {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
      });
    } catch {
      return;
    }

    try {
      await NoticeAPI.revoke(id);
      ElMessage.success("撤回成功");
      tableRef.value?.reload(true);
    } catch (error: unknown) {
      noticeActionLogger.error("撤回通知失败:", error);
    }
  });
}

function presentBatchDeleteResult(result: BatchDeleteResult) {
  if (result.successCount > 0) {
    tableRef.value?.reload(true);
  }

  if (result.failedCount === 0) {
    ElMessage.success(`删除成功，共 ${result.successCount} 条`);
    return;
  }

  const message = `删除完成：成功 ${result.successCount} 条，失败 ${result.failedCount} 条`;
  if (result.successCount > 0) {
    ElMessage.warning(message);
  } else {
    ElMessage.error(message);
  }
  batchDeleteResultDialogRef.value?.open(result);
}

// 删除通知公告
function handleDelete(row?: NoticePageVO) {
  const deleteIds = row?.id ? [row.id] : selectIds.value;
  if (deleteIds.length === 0) {
    ElMessage.warning("请勾选删除项");
    return;
  }

  const confirmMessage = row?.id
    ? `确认删除通知公告「${row.title ?? row.id}」？该操作不可撤销。`
    : `确认删除已选中的 ${deleteIds.length} 条通知公告？该操作不可撤销。`;

  void runExclusive(loading, async () => {
    try {
      await ElMessageBox.confirm(confirmMessage, "警告", {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
      });
    } catch {
      return;
    }

    try {
      presentBatchDeleteResult(await NoticeAPI.deleteByIds(deleteIds));
    } catch (error: unknown) {
      // 请求拦截器负责用户提示，这里保留页面侧错误上下文并消费拒绝。
      noticeBatchDeleteLogger.error("批量删除失败:", error);
    }
  });
}

const openDetailDialog = async (id: string) => {
  await noticeDetailDialogRef.value?.open(id);
};
</script>
