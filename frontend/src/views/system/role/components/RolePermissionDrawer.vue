<template>
  <ProDrawer
    v-model="visible"
    :title="drawerTitle"
    :size="drawerSize"
    :loading="drawerLoading"
    @submit="handleSubmit"
  >
    <div class="flex justify-between items-center mb-5">
      <el-input v-model="permKeywords" clearable class="w-[150px]" placeholder="菜单权限名称">
        <template #prefix>
          <AppIcon name="search" :size="16" />
        </template>
      </el-input>

      <div class="flex items-center gap-3">
        <el-button
          type="primary"
          size="small"
          plain
          class="ff-button-primary"
          @click="togglePermTree"
        >
          <template #icon>
            <AppIcon :name="isExpanded ? 'minimize' : 'maximize'" :size="15" />
          </template>
          {{ isExpanded ? "收缩" : "展开" }}
        </el-button>
        <el-button size="small" plain @click="toggleSelectAll">
          {{ isAllSelected ? "取消全选" : "全选" }}
        </el-button>
        <el-checkbox v-model="parentChildLinked" @change="handleParentChildLinkedChange">
          父子联动
        </el-checkbox>
        <el-tooltip placement="bottom">
          <template #content>
            如果只需勾选菜单权限，不需要勾选子菜单或者按钮权限，请关闭父子联动
          </template>
          <button type="button" class="ff-help-trigger" aria-label="父子联动说明">
            <AppIcon name="circle-help" :size="16" />
          </button>
        </el-tooltip>
      </div>
    </div>

    <el-tree
      ref="permTreeRef"
      node-key="id"
      show-checkbox
      :data="menuPermOptions"
      :filter-node-method="handlePermFilter"
      :default-expand-all="true"
      :check-strictly="!parentChildLinked"
      class="permission-tree"
      @check="syncCheckedCount"
      @check-change="syncCheckedCount"
    >
      <template #default="{ data }">
        {{ data.label }}
      </template>
    </el-tree>
  </ProDrawer>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import type { CheckboxValueType, TreeInstance } from "element-plus";
import { nextTick } from "vue";
import ProDrawer from "@/components/ProDrawer/index.vue";
import { DeviceEnum } from "@/enums/settings/device-enum";
import MenuAPI from "@/api/system/menu-api";
import RoleAPI, { type RolePageVO } from "@/api/system/role-api";
import { useAppStore } from "@/store/modules/app-store";

const emit = defineEmits<{
  success: [];
}>();

interface CheckedRole {
  id?: string;
  name?: string;
}

type ExpandableTreeNode = {
  expand: () => void;
  collapse: () => void;
};

type TreeWithNodeMap = TreeInstance & {
  store: {
    nodesMap: Record<string, ExpandableTreeNode>;
  };
};

type CheckedPermNode = OptionType & { id: string | number };

type OptionTree = OptionType & { children?: OptionType[] };

const appStore = useAppStore();
const visible = ref(false);
const drawerLoading = ref(false);
const checkedRole = ref<CheckedRole>({});
const permTreeRef = ref<TreeInstance | null>(null);
const menuPermOptions = ref<OptionType[]>([]);
const permKeywords = ref("");
const isExpanded = ref(true);
const parentChildLinked = ref(true);
const checkedCount = ref(0);

// 每次打开/关闭递增，丢弃上一次打开尚未返回的异步结果
let loadSeq = 0;

const drawerSize = computed(() => (appStore.device === DeviceEnum.DESKTOP ? "600px" : "90%"));
const drawerTitle = computed(() => `【${checkedRole.value.name ?? ""}】权限分配`);

function collectTreeIds(
  nodes: OptionType[],
  options: { leafOnly: boolean },
  result: (string | number)[] = []
): (string | number)[] {
  nodes.forEach((node) => {
    const children = (node as OptionTree).children;
    const hasChildren = Array.isArray(children) && children.length > 0;
    const id = (node as CheckedPermNode).id;

    if (hasChildren) {
      if (!options.leafOnly) {
        result.push(id);
      }
      collectTreeIds(children, options, result);
      return;
    }
    if (id !== undefined && id !== null) {
      result.push(id);
    }
  });
  return result;
}

const allPermIds = computed(() => collectTreeIds(menuPermOptions.value, { leafOnly: false }));

function syncCheckedCount() {
  checkedCount.value = permTreeRef.value?.getCheckedKeys(false).length ?? 0;
}

const isAllSelected = computed(
  () => allPermIds.value.length > 0 && checkedCount.value >= allPermIds.value.length
);

function resetPermTreeState() {
  permKeywords.value = "";
  isExpanded.value = true;
  parentChildLinked.value = true;
  checkedCount.value = 0;
  permTreeRef.value?.setCheckedKeys([]);
}

async function open(row: RolePageVO) {
  if (!row.id) return;

  const seq = ++loadSeq;
  visible.value = true;
  drawerLoading.value = true;
  checkedRole.value = {
    id: row.id,
    name: row.name,
  };
  resetPermTreeState();

  try {
    menuPermOptions.value = await MenuAPI.getOptions();
    if (seq !== loadSeq || !visible.value) return;
    await nextTick();

    const menuIds = await RoleAPI.getRoleMenuIds(row.id);
    if (seq !== loadSeq || !visible.value) return;

    // 父子联动时只回显叶子节点，避免父目录被单独勾选后与半选状态互相覆盖
    const leafIds = new Set(collectTreeIds(menuPermOptions.value, { leafOnly: true }).map(Number));
    menuIds.forEach((menuId) => {
      if (parentChildLinked.value && !leafIds.has(Number(menuId))) return;
      permTreeRef.value?.setChecked(menuId, true, false);
    });
    await nextTick();
    syncCheckedCount();
  } finally {
    if (seq === loadSeq) {
      drawerLoading.value = false;
    }
  }
}

function handleSubmit() {
  if (drawerLoading.value) return;
  const roleId = checkedRole.value.id;
  if (!roleId) return;
  const submitSeq = loadSeq;

  const checkedMenuIds =
    permTreeRef.value
      ?.getCheckedNodes(false, true)
      .map((node) => Number((node as CheckedPermNode).id))
      .filter((id) => !Number.isNaN(id)) ?? [];

  drawerLoading.value = true;
  RoleAPI.updateRoleMenus(roleId, checkedMenuIds)
    .then(() => {
      ElMessage.success("分配权限成功");
      emit("success");
      // 仅当仍是本次提交对应的抽屉时才关闭，避免误关期间重开的新表单
      if (submitSeq === loadSeq && visible.value) {
        visible.value = false;
      }
    })
    .finally(() => {
      if (submitSeq === loadSeq) {
        drawerLoading.value = false;
      }
    });
}

function togglePermTree() {
  isExpanded.value = !isExpanded.value;
  const nodesMap = (permTreeRef.value as TreeWithNodeMap | null)?.store.nodesMap;
  if (!nodesMap) return;

  Object.values(nodesMap).forEach((node) => {
    if (isExpanded.value) {
      node.expand();
      return;
    }
    node.collapse();
  });
}

function toggleSelectAll() {
  permTreeRef.value?.setCheckedKeys(isAllSelected.value ? [] : allPermIds.value);
  void nextTick(syncCheckedCount);
}

watch(permKeywords, (value) => {
  permTreeRef.value?.filter(value);
});

function handlePermFilter(value: string, data: { label?: string }) {
  if (!value) return true;
  return data.label?.includes(value) ?? false;
}

function handleParentChildLinkedChange(value: CheckboxValueType) {
  parentChildLinked.value = Boolean(value);
  void nextTick(syncCheckedCount);
}

watch(visible, (value) => {
  if (value) return;
  loadSeq += 1;
  drawerLoading.value = false;
});

defineExpose({
  open,
});
</script>
