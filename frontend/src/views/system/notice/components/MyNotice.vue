<template>
  <PageShell class="ff-management-page ff-my-notice-page">
    <ManagementToolbar
      ref="queryFormRef"
      :model="queryParams"
      @submit="handleQuery"
      @reset="handleResetQuery"
    >
      <el-form-item label="通知标题" prop="title" class="mb-0">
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
    </ManagementToolbar>

    <section class="ff-management-data">
      <ProTable ref="tableRef" title="我的通知" :request="requestTableData" :params="queryParams">
        <el-table-column type="index" label="序号" width="60" align="center" />
        <el-table-column label="通知标题" prop="title" min-width="200">
          <template #default="scope">
            <el-button
              type="primary"
              link
              class="ff-management-code-link"
              :title="scope.row.title"
              @click="handleReadNotice(scope.row.id)"
            >
              {{ scope.row.title }}
            </el-button>
          </template>
        </el-table-column>
        <el-table-column align="center" label="通知类型" width="150">
          <template #default="scope">
            <NoticeOptionTag kind="type" :value="scope.row.type" />
          </template>
        </el-table-column>
        <el-table-column align="left" label="发布人" prop="publisherName" width="100" />
        <el-table-column label="通知等级" width="100">
          <template #default="scope">
            <NoticeOptionTag kind="level" :value="scope.row.level" />
          </template>
        </el-table-column>
        <el-table-column key="releaseTime" align="left" label="发布时间" width="168">
          <template #default="scope">
            <span class="ff-management-code">{{ scope.row.publishTime || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="scope">
            <el-tag
              v-if="scope.row.isRead == 1"
              type="success"
              class="ff-status-tag ff-management-status success"
            >
              已读
            </el-tag>
            <el-tag v-else type="info" class="ff-status-tag ff-management-status info">未读</el-tag>
          </template>
        </el-table-column>
        <el-table-column align="right" fixed="right" label="操作" width="80">
          <template #default="scope">
            <div class="ff-management-row-actions">
              <el-button type="primary" size="small" link @click="handleReadNotice(scope.row.id)">
                查看
              </el-button>
            </div>
          </template>
        </el-table-column>

        <template #empty>
          <div class="ff-notice-empty">
            <AppIcon name="bell" :size="40" class="ff-notice-empty__icon" />
            <p class="ff-notice-empty__title">{{ t("notice.emptyTitle") }}</p>
            <p class="ff-notice-empty__desc">{{ t("notice.emptyDesc") }}</p>
          </div>
        </template>
      </ProTable>
    </section>

    <ProDialog
      v-model="noticeDialogVisible"
      :title="noticeDetail?.title ?? '通知详情'"
      width="min(800px, calc(100vw - 32px))"
      class="ff-my-notice-detail-dialog"
      :show-footer="false"
      @close="handleCloseNoticeDialog"
    >
      <div v-if="noticeDetail" class="ff-my-notice-detail__wrapper">
        <div class="ff-my-notice-detail__meta">
          <span>
            <AppIcon name="user" :size="15" />
            {{ noticeDetail.publisherName }}
          </span>
          <span class="ml-2">
            <AppIcon name="calendar" :size="15" />
            {{ noticeDetail.publishTime }}
          </span>
        </div>

        <div class="ff-my-notice-detail__content">
          <SafeHtml :content="noticeDetail.content" />
        </div>
      </div>
    </ProDialog>
  </PageShell>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import NoticeOptionTag from "./NoticeOptionTag.vue";
defineOptions({
  name: "MyNotice",
  inheritAttrs: false,
});

import ProDialog from "@/components/ProDialog/index.vue";
import SafeHtml from "@/components/SafeHtml/index.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { createPageRequest } from "@/utils/pro-table-request";
import NoticeAPI, {
  MyNoticePageQuery,
  NoticeDetailVO,
  NoticePageVO,
} from "@/api/system/notice-api";
import { NOTICE_READ_EVENT } from "@/constants/notice-events";

const { t } = useI18n();
const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);

const queryParams = reactive<Omit<MyNoticePageQuery, "pageNum" | "pageSize">>({});

const noticeDialogVisible = ref(false);
const noticeDetail = ref<NoticeDetailVO | null>(null);

// 查询通知公告
function handleQuery() {
  tableRef.value?.reload(true);
}

const requestTableData = createPageRequest<MyNoticePageQuery, NoticePageVO>(
  NoticeAPI.getMyNoticePage
);

// 重置通知公告查询
function handleResetQuery() {
  queryFormRef.value?.resetFields();
  tableRef.value?.reload(true);
}

// 阅读通知公告
async function handleReadNotice(id: string) {
  try {
    const data = await NoticeAPI.getDetail(id);
    noticeDialogVisible.value = true;
    noticeDetail.value = data;
    // 详情接口会标记已读：刷新列表状态并通知顶栏未读列表同步
    tableRef.value?.reload();
    window.dispatchEvent(new CustomEvent(NOTICE_READ_EVENT, { detail: { id } }));
  } catch {
    // 请求层已统一提示错误，失败时保持列表状态
  }
}

function handleCloseNoticeDialog() {
  noticeDialogVisible.value = false;
}
</script>
