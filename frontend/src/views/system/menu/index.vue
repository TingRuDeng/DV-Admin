<template>
  <PageShell class="ff-management-page ff-menu-page">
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
          placeholder="菜单名称"
          clearable
          @keyup.enter="handleQuery"
        >
          <template #prefix><AppIcon name="search" :size="15" /></template>
        </el-input>
      </el-form-item>

      <template #actions>
        <el-button
          v-hasPerm="['system:permissions:add']"
          type="primary"
          class="ff-button-primary"
          @click="handleOpenDialog('0')"
        >
          <template #icon><AppIcon name="plus" :size="15" /></template>
          新增菜单
        </el-button>
      </template>
    </ManagementToolbar>

    <section class="ff-management-data">
      <ProTable
        ref="tableRef"
        title="菜单数据"
        :request="requestTableData"
        :params="queryParams"
        :show-pagination="false"
        default-expand-all
        :tree-props="{
          children: 'children',
          hasChildren: 'hasChildren',
        }"
        @row-click="handleRowClick"
      >
        <template #default>
          <el-table-column label="菜单名称" min-width="170">
            <template #default="scope">
              <span class="inline-flex items-center gap-1.5">
                <AppIcon v-if="scope.row.icon" :name="scope.row.icon" :size="16" />
                {{ scope.row.name }}
              </span>
            </template>
          </el-table-column>

          <el-table-column label="类型" align="center" width="76">
            <template #default="scope">
              <el-tag v-if="scope.row.type === 'CATALOG'" class="ff-type-tag ff-type-tag--primary">
                目录
              </el-tag>
              <el-tag v-else-if="scope.row.type === 'MENU'" class="ff-type-tag">菜单</el-tag>
              <el-tag
                v-else-if="scope.row.type === 'BUTTON'"
                class="ff-type-tag ff-type-tag--muted"
              >
                按钮
              </el-tag>
              <el-tag
                v-else-if="scope.row.type === 'EXTLINK'"
                class="ff-type-tag ff-type-tag--muted"
              >
                外链
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            label="路由名称"
            align="left"
            width="116"
            prop="routeName"
            show-overflow-tooltip
          >
            <template #default="scope">
              <span class="ff-management-code">{{ scope.row.routeName || "—" }}</span>
            </template>
          </el-table-column>
          <el-table-column
            label="路由路径"
            align="left"
            width="116"
            prop="routePath"
            show-overflow-tooltip
          >
            <template #default="scope">
              <span class="ff-management-code">{{ scope.row.routePath || "—" }}</span>
            </template>
          </el-table-column>
          <el-table-column
            label="组件路径"
            align="left"
            min-width="170"
            prop="component"
            show-overflow-tooltip
          >
            <template #default="scope">
              <span class="ff-management-code">{{ scope.row.component || "—" }}</span>
            </template>
          </el-table-column>
          <el-table-column
            label="权限标识"
            align="left"
            min-width="168"
            prop="perm"
            show-overflow-tooltip
          >
            <template #default="scope">
              <span class="ff-management-code">{{ scope.row.perm || "—" }}</span>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="78">
            <template #default="scope">
              <el-tag
                v-if="scope.row.visible === 1"
                class="ff-status-tag ff-management-status success"
              >
                显示
              </el-tag>
              <el-tag v-else class="ff-status-tag ff-management-status info">隐藏</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="排序" align="center" width="64" prop="sort">
            <template #default="{ row }">
              <span class="ff-management-sort">{{ row.sort }}</span>
            </template>
          </el-table-column>
          <el-table-column fixed="right" label="操作" align="right" width="160">
            <template #default="scope">
              <div class="ff-management-row-actions">
                <el-button
                  v-if="scope.row.type === 'CATALOG' || scope.row.type === 'MENU'"
                  v-hasPerm="['system:permissions:add']"
                  type="primary"
                  link
                  size="small"
                  @click.stop="handleOpenDialog(scope.row.id)"
                >
                  新增
                </el-button>

                <el-button
                  v-hasPerm="['system:permissions:edit']"
                  type="primary"
                  link
                  size="small"
                  @click.stop="handleOpenDialog(undefined, scope.row.id)"
                >
                  编辑
                </el-button>
                <el-button
                  v-hasPerm="['system:permissions:delete']"
                  type="danger"
                  link
                  size="small"
                  @click.stop="handleDelete(scope.row.id)"
                >
                  删除
                </el-button>
              </div>
            </template>
          </el-table-column>
        </template>

        <template #empty>
          <div class="ff-table-empty">
            <AppIcon name="menu" :size="36" class="ff-table-empty__icon" />
            <p class="ff-table-empty__text">当前没有菜单记录</p>
          </div>
        </template>
      </ProTable>
    </section>

    <MenuFormDrawer ref="menuFormDrawerRef" @success="handleQuery" />
  </PageShell>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import PageShell from "@/components/PageShell/index.vue";
import ManagementToolbar from "@/components/ManagementToolbar/index.vue";
import ProTable from "@/components/ProTable/index.vue";
import type { ProTableExpose } from "@/components/ProTable/types";
import { createListRequest } from "@/utils/pro-table-request";

import MenuAPI, { MenuQuery, MenuVO } from "@/api/system/menu-api";
import MenuFormDrawer from "./components/MenuFormDrawer.vue";

defineOptions({
  name: "SysMenu",
  inheritAttrs: false,
});

const queryFormRef = ref<InstanceType<typeof ManagementToolbar> | null>(null);
const menuFormDrawerRef = ref<InstanceType<typeof MenuFormDrawer> | null>(null);
const tableRef = ref<ProTableExpose | null>(null);

const loading = ref(false);
// 查询参数
const queryParams = reactive<MenuQuery>({});

// 选择表格的行菜单ID
const selectedMenuId = ref<string | undefined>();

const requestTableData = createListRequest<MenuQuery, MenuVO>(MenuAPI.getList);

// 查询菜单
function handleQuery() {
  tableRef.value?.reload(true);
}

// 重置查询
function handleResetQuery() {
  queryFormRef.value?.resetFields();
  tableRef.value?.reload(true);
}

// 行点击事件
function handleRowClick(row: MenuVO) {
  selectedMenuId.value = row.id;
}

/**
 * 打开表单弹窗
 *
 * @param parent 父菜单ID
 * @param menuId 菜单ID
 */
async function handleOpenDialog(parent?: string, menuId?: string) {
  if (menuId) {
    await menuFormDrawerRef.value?.openEdit(menuId);
    return;
  }

  await menuFormDrawerRef.value?.openCreate(parent);
}

// 删除菜单
function handleDelete(menuId: string) {
  if (!menuId) {
    ElMessage.warning("请勾选删除项");
    return false;
  }

  ElMessageBox.confirm("确认删除该菜单? 请确保菜单下无子项。", "警告", {
    confirmButtonText: "确定",
    cancelButtonText: "取消",
    type: "warning",
  }).then(
    () => {
      loading.value = true;
      MenuAPI.deleteById(menuId)
        .then(() => {
          ElMessage.success("删除成功");
          tableRef.value?.reload(true);
        })
        .finally(() => {
          loading.value = false;
        });
    },
    () => undefined
  );
}
</script>
