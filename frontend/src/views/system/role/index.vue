<template>
  <PageShell class="ff-management-page ff-role-page">
    <ManagementToolbar
      ref="queryFormRef"
      :model="queryParams"
      @submit="handleQuery"
      @reset="handleResetQuery"
    >
      <el-form-item prop="search" label="关键字">
        <el-input
          v-model="queryParams.search"
          class="ff-management-toolbar__keyword"
          placeholder="角色名称"
          clearable
          @keyup.enter="handleQuery"
        />
      </el-form-item>

      <template #actions>
        <el-button
          v-hasPerm="['system:roles:add']"
          type="primary"
          class="ff-button-primary"
          @click="handleOpenDialog()"
        >
          <template #icon><AppIcon name="plus" :size="15" /></template>
          新增角色
        </el-button>
        <el-button
          v-hasPerm="['system:roles:delete']"
          type="danger"
          plain
          :loading="loading"
          :disabled="ids.length === 0 || loading"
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
        title="角色数据"
        :request="requestTableData"
        :params="queryParams"
        @selection-change="handleSelectionChange"
      >
        <template #actions>
          <ColumnSelector
            :all-columns="ROLE_COLUMNS"
            :visible-columns="visibleColumns"
            @update:visible-columns="(v) => (visibleColumns = v)"
            @reset="resetColumns"
          />
        </template>

        <template #default>
          <el-table-column type="selection" width="55" align="center" />
          <el-table-column
            v-if="isVisible('sort')"
            label="排序"
            align="center"
            width="80"
            prop="sort"
          >
            <template #default="{ row }">
              <span class="ff-management-sort">{{ row.sort }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="isVisible('name')" label="角色名称" prop="name" min-width="100" />
          <el-table-column v-if="isVisible('status')" label="状态" align="center" width="100">
            <template #default="scope">
              <el-tag
                :type="scope.row.status === 1 ? 'success' : 'info'"
                class="ff-status-tag ff-management-status"
                :class="scope.row.status === 1 ? 'success' : 'info'"
              >
                {{ scope.row.status === 1 ? "正常" : "禁用" }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            v-if="isVisible('isDefault')"
            label="是否默认角色"
            align="center"
            width="120"
          >
            <template #default="scope">
              <el-tag
                :type="scope.row.isDefault ? 'success' : 'info'"
                class="ff-status-tag"
                :class="scope.row.isDefault ? 'success' : 'info'"
              >
                {{ scope.row.isDefault ? "是" : "否" }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isVisible('desc')" label="备注" prop="desc" min-width="200" />
          <el-table-column fixed="right" label="操作" align="right" width="260">
            <template #default="scope">
              <div class="ff-management-row-actions">
                <el-button
                  v-hasPerm="'system:roles:edit'"
                  type="primary"
                  link
                  size="small"
                  @click="handleOpenAssignPermDialog(scope.row)"
                >
                  <template #icon><AppIcon name="shield-check" :size="14" /></template>
                  分配权限
                </el-button>
                <el-button
                  v-hasPerm="'system:roles:edit'"
                  type="primary"
                  link
                  size="small"
                  @click="handleOpenDialog(scope.row.id)"
                >
                  <template #icon><AppIcon name="pencil" :size="14" /></template>
                  编辑
                </el-button>
                <el-button
                  v-hasPerm="'system:roles:delete'"
                  type="danger"
                  link
                  :loading="loading"
                  :disabled="loading"
                  size="small"
                  @click="handleDelete(scope.row.id)"
                >
                  <template #icon><AppIcon name="trash" :size="14" /></template>
                  删除
                </el-button>
              </div>
            </template>
          </el-table-column>
        </template>

        <template #empty>
          <div class="ff-table-empty">
            <AppIcon name="shield" :size="36" class="ff-table-empty__icon" />
            <p class="ff-table-empty__text">当前没有角色记录</p>
          </div>
        </template>
      </ProTable>
    </section>

    <RoleFormDrawer ref="roleFormDrawerRef" @success="handleQuery" />

    <RolePermissionDrawer ref="rolePermissionDrawerRef" @success="handleQuery" />

    <BatchDeleteResultDialog
      ref="batchDeleteResultDialogRef"
      :retry-action="RoleAPI.retryBatchDelete"
      @changed="handleQuery"
    />
  </PageShell>
</template>

<script setup lang="ts">
import BatchDeleteResultDialog from "@/components/BatchDeleteResultDialog/index.vue";
import ColumnSelector from "@/components/ColumnSelector/index.vue";
import type { ColumnDef } from "@/components/ColumnSelector/index.vue";
import { useColumnVisibility } from "@/composables/useColumnVisibility";
import PageShell from "@/components/PageShell/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { createPageRequest } from "@/utils/pro-table-request";
import { runExclusive } from "@/utils/exclusive-action";
import { createLogger } from "@/utils/logger";

import RoleAPI, { RolePageQuery, RolePageVO } from "@/api/system/role-api";
import type { BatchDeleteResult } from "@/api/system/batch-delete";
import RoleFormDrawer from "./components/RoleFormDrawer.vue";
import RolePermissionDrawer from "./components/RolePermissionDrawer.vue";

const roleBatchDeleteLogger = createLogger("RoleBatchDelete");

// 列显示/隐藏
const ROLE_COLUMNS: ColumnDef[] = [
  { key: "sort", label: "排序" },
  { key: "name", label: "角色名称", required: true },
  { key: "status", label: "状态" },
  { key: "isDefault", label: "是否默认" },
  { key: "desc", label: "备注" },
];
const {
  visibleColumns,
  isVisible,
  reset: resetColumns,
} = useColumnVisibility(
  "sys-role:columns",
  ROLE_COLUMNS.map((c) => c.key)
);

defineOptions({
  name: "Role",
  inheritAttrs: false,
});

const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const roleFormDrawerRef = ref<InstanceType<typeof RoleFormDrawer> | null>(null);
const rolePermissionDrawerRef = ref<InstanceType<typeof RolePermissionDrawer> | null>(null);
const batchDeleteResultDialogRef = ref<InstanceType<typeof BatchDeleteResultDialog> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);

const loading = ref(false);
const ids = ref<number[]>([]);

const queryParams = reactive<Omit<RolePageQuery, "pageNum" | "pageSize">>({});

const requestTableData = createPageRequest<RolePageQuery, RolePageVO>(RoleAPI.getPage);

// 查询（重置页码后获取数据）
function handleQuery() {
  tableRef.value?.reload(true);
}

// 重置查询
function handleResetQuery() {
  queryFormRef.value?.resetFields();
  tableRef.value?.reload(true);
}

// 行复选框选中
function handleSelectionChange(selection: unknown[]) {
  const rows = selection as RolePageVO[];
  ids.value = rows.map((item) => Number(item.id)).filter((id) => !Number.isNaN(id));
}

async function handleOpenDialog(roleId?: string) {
  if (roleId) {
    await roleFormDrawerRef.value?.openEdit(roleId);
    return;
  }

  await roleFormDrawerRef.value?.openCreate();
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

// 删除角色
function handleDelete(roleId?: number) {
  const roleIds = roleId !== undefined ? [roleId] : ids.value;
  if (roleIds.length === 0) {
    ElMessage.warning("请勾选删除项");
    return;
  }

  void runExclusive(loading, async () => {
    try {
      await ElMessageBox.confirm("确认删除已选中的角色? 该操作不可撤销。", "警告", {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
      });
    } catch {
      ElMessage.info("已取消删除");
      return;
    }

    try {
      presentBatchDeleteResult(await RoleAPI.deleteByIds(roleIds));
    } catch (error: unknown) {
      // 请求拦截器负责用户提示，这里保留页面侧错误上下文并消费拒绝。
      roleBatchDeleteLogger.error("批量删除失败:", error);
    }
  });
}

async function handleOpenAssignPermDialog(row: RolePageVO) {
  await rolePermissionDrawerRef.value?.open(row);
}
</script>
