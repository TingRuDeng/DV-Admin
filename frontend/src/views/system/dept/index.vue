<template>
  <PageShell class="ff-management-page ff-dept-page">
    <ManagementToolbar
      ref="queryFormRef"
      :model="queryParams"
      @submit="handleQuery"
      @reset="handleResetQuery"
    >
      <el-form-item label="关键字" prop="search" class="mb-0">
        <el-input
          v-model="queryParams.search"
          class="ff-management-toolbar__keyword"
          placeholder="输入部门名称"
          clearable
          @keyup.enter="handleQuery"
        >
          <template #prefix><AppIcon name="search" :size="15" /></template>
        </el-input>
      </el-form-item>

      <el-form-item label="部门状态" prop="status" class="mb-0">
        <el-select
          v-model="queryParams.status"
          class="ff-management-toolbar__select"
          placeholder="状态"
          clearable
        >
          <template v-if="hasFilterValue(queryParams.status)" #prefix>
            <span class="ff-management-toolbar__filter-prefix">状态</span>
          </template>
          <el-option :value="1" label="正常" />
          <el-option :value="0" label="禁用" />
        </el-select>
      </el-form-item>

      <template #actions>
        <el-button
          v-hasPerm="['system:departments:add']"
          type="primary"
          class="ff-button-primary"
          @click="handleOpenDialog()"
        >
          <template #icon><AppIcon name="plus" :size="15" /></template>
          新增部门
        </el-button>
        <el-button
          v-hasPerm="['system:departments:delete']"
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
        title="部门数据"
        :request="requestTableData"
        :params="queryParams"
        :show-pagination="false"
        :tree-props="{ children: 'children', hasChildren: 'hasChildren' }"
        :expand-row-keys="rootExpandKeys"
        @selection-change="handleSelectionChange"
      >
        <template #default>
          <el-table-column type="selection" width="55" align="center" />
          <el-table-column prop="sort" label="排序" width="100" align="center">
            <template #default="{ row }">
              <span class="ff-management-sort">{{ row.sort }}</span>
            </template>
          </el-table-column>
          <el-table-column prop="name" label="部门名称" min-width="200" />
          <el-table-column prop="status" label="状态" width="120">
            <template #default="scope">
              <el-tag
                :type="scope.row.status == 1 ? 'success' : 'info'"
                class="ff-status-tag ff-management-status"
                :class="scope.row.status == 1 ? 'success' : 'info'"
              >
                {{ scope.row.status == 1 ? "正常" : "禁用" }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" fixed="right" align="right" width="160">
            <template #default="scope">
              <div class="ff-management-row-actions">
                <el-button
                  v-hasPerm="['system:departments:add']"
                  type="primary"
                  link
                  size="small"
                  @click.stop="handleOpenDialog(scope.row.id, undefined)"
                >
                  新增
                </el-button>
                <el-button
                  v-hasPerm="['system:departments:edit']"
                  type="primary"
                  link
                  size="small"
                  @click.stop="handleOpenDialog(scope.row.parentId, scope.row.id)"
                >
                  编辑
                </el-button>
                <el-button
                  v-hasPerm="['system:departments:delete']"
                  type="danger"
                  link
                  size="small"
                  @click.stop="handleDelete(scope.row)"
                >
                  删除
                </el-button>
              </div>
            </template>
          </el-table-column>
        </template>

        <template #empty>
          <div class="ff-table-empty">
            <AppIcon name="building-2" :size="36" class="ff-table-empty__icon" />
            <p class="ff-table-empty__text">当前没有部门记录</p>
          </div>
        </template>
      </ProTable>
    </section>

    <DeptFormDrawer
      ref="deptFormRef"
      v-model="dialog.visible"
      :title="dialog.title"
      :model="formData"
      :rules="rules"
      :loading="formLoading"
      :dept-options="deptOptions"
      @submit="handleSubmit"
      @close="handleCloseDialog"
    />
  </PageShell>
</template>

<script setup lang="ts">
defineOptions({
  name: "Dept",
  inheritAttrs: false,
});

import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { createListRequest } from "@/utils/pro-table-request";
import { hasFilterValue } from "@/utils/filter-value";
import { runExclusive } from "@/utils/exclusive-action";
import { createLogger } from "@/utils/logger";
import DeptAPI, { DeptForm, DeptQuery, DeptVO } from "@/api/system/dept-api";
import DeptFormDrawer from "./components/DeptFormDrawer.vue";

const deptLogger = createLogger("Dept");

const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const deptFormRef = ref<InstanceType<typeof DeptFormDrawer> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);

const formLoading = ref(false);
const loading = ref(false);
const selectIds = ref<string[]>([]);
const rootExpandKeys = ref<string[]>([]);
const queryParams = reactive<DeptQuery>({});

const dialog = reactive({
  title: "",
  visible: false,
});

// 每次打开/关闭递增，丢弃过期请求，避免快速切换部门时把上一单数据写进当前表单
let loadSeq = 0;

const deptOptions = ref<OptionType[]>([]);
const formData = reactive<DeptForm>({
  status: 1,
  parentId: undefined,
  sort: 1,
});

const rules = reactive({
  name: [{ required: true, message: "部门名称不能为空", trigger: "blur" }],
  sort: [{ required: true, message: "显示排序不能为空", trigger: "blur" }],
});

// 返回结果后记录顶层部门，供 el-table 首次渲染时默认展开首层
const requestTableData = createListRequest<DeptQuery, DeptVO>(
  async (query) => {
    const list = await DeptAPI.getList(query);
    rootExpandKeys.value = list.filter((item) => !item.parentId).map((item) => String(item.id));
    return list;
  },
  { stripPagination: true }
);

function handleQuery() {
  tableRef.value?.reload(true);
}

function handleResetQuery() {
  queryFormRef.value?.resetFields();
  tableRef.value?.reload(true);
}

function handleSelectionChange(selection: unknown[]) {
  const rows = selection as DeptVO[];
  selectIds.value = rows.map((item) => item.id).filter((id): id is string => Boolean(id));
}

async function handleOpenDialog(parentId?: string, deptId?: string) {
  const seq = ++loadSeq;
  dialog.visible = true;
  formLoading.value = true;
  try {
    const options = await DeptAPI.getOptions();
    if (seq !== loadSeq || !dialog.visible) return;
    deptOptions.value = options;

    if (deptId) {
      dialog.title = "修改部门";
      const data = await DeptAPI.getFormData(deptId);
      if (seq !== loadSeq || !dialog.visible) return;
      Object.assign(formData, data);
    } else {
      dialog.title = "新增部门";
      formData.parentId = parentId;
    }
  } catch {
    // 接口层已统一提示错误，这里只负责关闭抽屉并释放加载态
    if (seq === loadSeq) {
      dialog.visible = false;
    }
  } finally {
    if (seq === loadSeq) {
      formLoading.value = false;
    }
  }
}

function handleSubmit() {
  // 记录提交时的抽屉代数，迟到响应不得关闭或清空期间重开的其他抽屉
  const submitSeq = loadSeq;
  if (!dialog.visible) {
    if (submitSeq === loadSeq) {
      formLoading.value = false;
    }
    return;
  }
  formLoading.value = true;
  deptFormRef.value?.validate((valid: boolean) => {
    // 校验回调是异步的，期间弹窗可能已关闭或重开，过期校验结果不得再提交
    if (submitSeq !== loadSeq || !dialog.visible) {
      if (submitSeq === loadSeq) {
        formLoading.value = false;
      }
      return;
    }
    if (valid) {
      const deptId = formData.id;
      if (deptId) {
        DeptAPI.update(deptId, formData)
          .then(() => {
            ElMessage.success("修改成功");
            tableRef.value?.reload(true);
            if (submitSeq === loadSeq && dialog.visible) {
              handleCloseDialog();
            }
          })
          .finally(() => {
            if (submitSeq === loadSeq) {
              formLoading.value = false;
            }
          });
      } else {
        DeptAPI.create(formData)
          .then(() => {
            ElMessage.success("新增成功");
            tableRef.value?.reload(true);
            if (submitSeq === loadSeq && dialog.visible) {
              handleCloseDialog();
            }
          })
          .finally(() => {
            if (submitSeq === loadSeq) {
              formLoading.value = false;
            }
          });
      }
      return;
    }

    if (submitSeq === loadSeq) {
      formLoading.value = false;
    }
  });
}

function handleDelete(row?: DeptVO) {
  const deptIds = row?.id ? [row.id] : selectIds.value;
  if (deptIds.length === 0) {
    ElMessage.warning("请勾选删除项");
    return;
  }

  const confirmMessage = row?.id
    ? `确认删除部门「${row.name ?? row.id}」？请确保部门下无子部门。`
    : `确认删除已选中的 ${deptIds.length} 个部门？请确保部门下无子部门。`;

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
      await DeptAPI.deleteByIds(deptIds);
      ElMessage.success("删除成功");
      tableRef.value?.reload(true);
    } catch (error: unknown) {
      // 请求拦截器负责用户提示，这里保留页面侧错误上下文并消费拒绝。
      deptLogger.error("删除部门失败:", error);
    }
  });
}

function resetForm() {
  deptFormRef.value?.resetFields();
  deptFormRef.value?.clearValidate();

  formData.id = undefined;
  formData.name = undefined;
  formData.parentId = undefined;
  formData.status = 1;
  formData.sort = 1;
}

function handleCloseDialog() {
  loadSeq += 1;
  dialog.visible = false;
  formLoading.value = false;
  resetForm();
}
</script>
