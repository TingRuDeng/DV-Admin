<!-- 用户管理 -->
<template>
  <PageShell class="ff-management-page ff-user-page">
    <div class="ff-user-page__grid">
      <aside class="ff-side-panel">
        <DeptTree
          v-model="queryParams.deptId"
          class="ff-user-page__dept-tree"
          @node-click="handleQuery"
        />
      </aside>

      <section class="ff-user-page__main">
        <ManagementToolbar
          ref="queryFormRef"
          :model="queryParams"
          :overflow-perms="['system:users:import', 'system:users:export', 'system:users:delete']"
          @submit="handleQuery"
          @reset="handleResetQuery"
        >
          <el-form-item label="关键字" prop="search">
            <el-input
              v-model="queryParams.search"
              class="ff-management-toolbar__keyword"
              placeholder="用户名/昵称/拼音/手机号"
              clearable
              @keyup.enter="handleQuery"
            >
              <template #prefix><AppIcon name="search" :size="15" /></template>
            </el-input>
          </el-form-item>

          <el-form-item label="状态" prop="isActive">
            <el-select
              v-model="queryParams.isActive"
              class="ff-management-toolbar__select"
              placeholder="状态"
              clearable
            >
              <template v-if="hasFilterValue(queryParams.isActive)" #prefix>
                <span class="ff-management-toolbar__filter-prefix">状态</span>
              </template>
              <el-option label="正常" :value="1" />
              <el-option label="禁用" :value="0" />
            </el-select>
          </el-form-item>

          <el-form-item v-if="canQueryRoles" label="角色" prop="roleId">
            <el-select
              v-model="queryParams.roleId"
              class="ff-management-toolbar__select"
              placeholder="角色"
              clearable
              filterable
            >
              <template v-if="hasFilterValue(queryParams.roleId)" #prefix>
                <span class="ff-management-toolbar__filter-prefix">角色</span>
              </template>
              <el-option
                v-for="item in roleOptions"
                :key="item.id"
                :label="item.label"
                :value="item.id"
              />
            </el-select>
          </el-form-item>

          <template #actions>
            <el-button
              v-hasPerm="['system:users:add']"
              type="primary"
              class="ff-button-primary"
              @click="handleOpenDialog()"
            >
              <template #icon><AppIcon name="plus" :size="15" /></template>
              新增用户
            </el-button>
          </template>

          <template #overflow-actions>
            <el-dropdown-item v-if="canImportUsers" @click="importDialogVisible = true">
              <AppIcon name="upload" :size="15" />
              导入用户
            </el-dropdown-item>
            <el-dropdown-item v-if="canExportUsers" :disabled="exporting" @click="handleExport">
              <AppIcon name="download" :size="15" />
              导出用户
            </el-dropdown-item>
            <el-dropdown-item
              v-if="canDeleteUsers"
              :divided="canImportUsers || canExportUsers"
              class="ff-management-overflow-menu__danger"
              :disabled="selectIds.length === 0 || loading"
              @click="handleDelete()"
            >
              <AppIcon name="trash" :size="15" />
              批量删除
            </el-dropdown-item>
          </template>
        </ManagementToolbar>

        <section class="ff-management-data">
          <ProTable
            ref="tableRef"
            title="用户数据"
            :request="requestTableData"
            :params="queryParams"
            @selection-change="handleSelectionChange"
          >
            <template #actions>
              <ColumnSelector
                :all-columns="USER_COLUMNS"
                :visible-columns="visibleColumns"
                @update:visible-columns="(v) => (visibleColumns = v)"
                @reset="resetColumns"
              />
            </template>

            <template #default>
              <el-table-column type="selection" width="50" align="center" />
              <el-table-column v-if="isVisible('username')" label="用户名" prop="username" />
              <el-table-column v-if="isVisible('name')" label="昵称" width="140" prop="name" />
              <el-table-column
                v-if="isVisible('deptName')"
                label="部门"
                width="120"
                prop="deptName"
              />
              <el-table-column
                v-if="isVisible('roleNames')"
                label="角色"
                prop="roleNames"
                min-width="140"
              >
                <template #default="scope">
                  <UserRoleTags :value="scope.row.roleNames" />
                </template>
              </el-table-column>
              <el-table-column
                v-if="isVisible('mobile')"
                label="手机号码"
                prop="mobile"
                width="120"
              >
                <template #default="scope">
                  <span class="ff-management-code">{{ scope.row.mobile || "—" }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="isVisible('email')" label="邮箱" prop="email" min-width="150">
                <template #default="scope">
                  <span>{{ scope.row.email || "—" }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="isVisible('isActive')" label="状态" prop="isActive" width="80">
                <template #default="scope">
                  <UserStatusTag :value="scope.row.isActive" />
                </template>
              </el-table-column>
              <el-table-column label="操作" fixed="right" align="right" width="180">
                <template #default="scope">
                  <div class="ff-management-row-actions">
                    <el-button
                      v-hasPerm="'system:users:password:reset'"
                      type="primary"
                      size="small"
                      link
                      @click="handleResetPassword(scope.row)"
                    >
                      重置密码
                    </el-button>
                    <el-button
                      v-hasPerm="'system:users:edit'"
                      type="primary"
                      link
                      size="small"
                      @click="handleOpenDialog(scope.row.id)"
                    >
                      编辑
                    </el-button>
                    <el-button
                      v-hasPerm="'system:users:delete'"
                      type="danger"
                      link
                      :loading="loading"
                      :disabled="loading"
                      size="small"
                      @click="handleDelete(scope.row.id)"
                    >
                      删除
                    </el-button>
                  </div>
                </template>
              </el-table-column>
            </template>

            <template #empty>
              <div class="ff-table-empty">
                <AppIcon name="users" :size="36" class="ff-table-empty__icon" />
                <p class="ff-table-empty__text">当前没有用户记录</p>
              </div>
            </template>
          </ProTable>
        </section>
      </section>
    </div>

    <UserFormDrawer ref="userFormDrawerRef" @success="handleQuery" />

    <UserResetPasswordDialog ref="userResetPasswordDialogRef" @success="handleQuery" />

    <UserImport
      v-model="importDialogVisible"
      :dept-id="queryParams.deptId"
      @import-success="handleQuery()"
    />

    <BatchDeleteResultDialog
      ref="batchDeleteResultDialogRef"
      :retry-action="UserAPI.retryBatchDelete"
      @changed="handleQuery"
    />
  </PageShell>
</template>

<script setup lang="ts">
import BatchDeleteResultDialog from "@/components/BatchDeleteResultDialog/index.vue";
import ColumnSelector from "@/components/ColumnSelector/index.vue";
import type { ColumnDef } from "@/components/ColumnSelector/index.vue";
import PageShell from "@/components/PageShell/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { createPageRequest } from "@/utils/pro-table-request";
import { runExclusive } from "@/utils/exclusive-action";
import { downloadEncodedFile } from "@/utils/file-download";
import { createLogger } from "@/utils/logger";
import { useColumnVisibility } from "@/composables/useColumnVisibility";
import { hasFilterValue } from "@/utils/filter-value";

import type { UserInfo } from "@/api/auth-api";
import type { BatchDeleteResult } from "@/api/system/batch-delete";
import RoleAPI from "@/api/system/role-api";
import UserAPI, { UserPageQuery, UserPageVO } from "@/api/system/user-api";

import DeptTree from "./components/DeptTree.vue";
import UserImport from "./components/UserImport.vue";
import UserFormDrawer from "./components/UserFormDrawer.vue";
import UserResetPasswordDialog from "./components/UserResetPasswordDialog.vue";
import UserRoleTags from "./components/UserRoleTags.vue";
import UserStatusTag from "./components/UserStatusTag.vue";
import { useUserStore } from "@/store";
import { hasPerm } from "@/utils/auth";

const userBatchDeleteLogger = createLogger("UserBatchDelete");
const userStore = useUserStore();
defineOptions({
  name: "User",
  inheritAttrs: false,
});

// 列显示/隐藏
const USER_COLUMNS: ColumnDef[] = [
  { key: "username", label: "用户名", required: true },
  { key: "name", label: "昵称" },
  { key: "deptName", label: "部门" },
  { key: "roleNames", label: "角色" },
  { key: "mobile", label: "手机号码" },
  { key: "email", label: "邮箱" },
  { key: "isActive", label: "状态" },
];
const {
  visibleColumns,
  isVisible,
  reset: resetColumns,
} = useColumnVisibility(
  "sys-user:columns",
  USER_COLUMNS.map((c) => c.key)
);

const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const userFormDrawerRef = ref<InstanceType<typeof UserFormDrawer> | null>(null);
const userResetPasswordDialogRef = ref<InstanceType<typeof UserResetPasswordDialog> | null>(null);
const batchDeleteResultDialogRef = ref<InstanceType<typeof BatchDeleteResultDialog> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);

const queryParams = reactive<Omit<UserPageQuery, "pageNum" | "pageSize">>({});

const loading = ref(false);
const exporting = ref(false);

// 选中的用户ID
const selectIds = ref<string[]>([]);
// 导入弹窗显示状态
const importDialogVisible = ref(false);

const canImportUsers = computed(() => hasPerm("system:users:import"));
const canExportUsers = computed(() => hasPerm("system:users:export"));
const canDeleteUsers = computed(() => hasPerm("system:users:delete"));
const canQueryRoles = computed(() => hasPerm("system:roles:query"));

const roleOptions = ref<OptionType[]>([]);
let roleOptionsRequested = false;
let roleOptionsDisposed = false;
const userRoleFilterLogger = createLogger("UserRoleFilter");

async function loadRoleOptions() {
  if (!canQueryRoles.value || roleOptionsRequested) {
    return;
  }
  roleOptionsRequested = true;
  try {
    const options = await RoleAPI.getOptions();
    if (!roleOptionsDisposed) {
      roleOptions.value = options;
    }
  } catch (error: unknown) {
    if (!roleOptionsDisposed) {
      userRoleFilterLogger.error("加载角色选项失败:", error);
    }
  }
}

watch(
  canQueryRoles,
  (allowed) => {
    if (allowed) {
      void loadRoleOptions();
    }
  },
  { immediate: true }
);

onBeforeUnmount(() => {
  roleOptionsDisposed = true;
});

async function handleExport() {
  exporting.value = true;
  try {
    downloadEncodedFile(
      await UserAPI.export(queryParams.roleId == null ? undefined : { roleId: queryParams.roleId })
    );
    ElMessage.success("导出成功");
  } finally {
    exporting.value = false;
  }
}

const requestTableData = createPageRequest<UserPageQuery, UserPageVO>(UserAPI.getPage);

// 查询（重置页码后获取数据）
function handleQuery() {
  tableRef.value?.reload(true);
}

// 重置查询
function handleResetQuery() {
  queryFormRef.value?.resetFields();
  queryParams.deptId = undefined;
  queryParams.roleId = undefined;
  tableRef.value?.reload(true);
}

// 选中项发生变化
function handleSelectionChange(selection: unknown[]) {
  const rows = selection as UserPageVO[];
  selectIds.value = rows.map((item) => item.id).filter((id): id is string => Boolean(id));
}

// 重置密码
function handleResetPassword(row: UserPageVO) {
  userResetPasswordDialogRef.value?.open(row.id, row.username);
}

/**
 * 打开弹窗
 *
 * @param id 用户ID
 */
async function handleOpenDialog(id?: string) {
  if (id) {
    await userFormDrawerRef.value?.openEdit(id);
  } else {
    await userFormDrawerRef.value?.openCreate();
  }
}

/**
 * 检查是否删除当前登录用户
 * @param singleId 单个删除的用户ID
 * @param selectedIds 批量删除的用户ID数组
 * @param currentUserInfo 当前用户信息
 * @returns 是否包含当前用户
 */
function isDeletingCurrentUser(
  singleId?: string,
  selectedIds: string[] = [],
  currentUserInfo?: Pick<UserInfo, "id">
): boolean {
  const currentUserId = currentUserInfo?.id;
  if (!currentUserId) return false;

  // 单个删除检查
  if (singleId && singleId === currentUserId) {
    return true;
  }

  // 批量删除检查
  if (!singleId && selectedIds.length > 0) {
    return selectedIds.includes(currentUserId);
  }

  return false;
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

/**
 * 删除用户
 *
 * @param id  用户ID
 */
function handleDelete(id?: string) {
  const userIds = id !== undefined ? [id] : selectIds.value;
  if (userIds.length === 0) {
    ElMessage.warning("请勾选删除项");
    return;
  }

  // 安全检查：防止删除当前登录用户
  const currentUserInfo = userStore.userInfo;
  if (isDeletingCurrentUser(id, selectIds.value, currentUserInfo)) {
    ElMessage.error("不能删除当前登录用户");
    return;
  }

  void runExclusive(loading, async () => {
    try {
      await ElMessageBox.confirm("确认删除已选中的用户? 该操作不可撤销。", "警告", {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
      });
    } catch {
      return;
    }

    try {
      presentBatchDeleteResult(await UserAPI.deleteByIds(userIds));
    } catch (error: unknown) {
      // 请求拦截器负责用户提示，这里保留页面侧错误上下文并消费拒绝。
      userBatchDeleteLogger.error("批量删除失败:", error);
    }
  });
}
</script>
