<!-- 部门树 -->
<template>
  <el-card shadow="never">
    <el-input v-model="deptName" placeholder="部门名称" clearable>
      <template #prefix>
        <AppIcon name="search" :size="16" />
      </template>
    </el-input>

    <el-tree
      ref="deptTreeRef"
      class="mt-2"
      node-key="id"
      :data="deptList"
      :props="{ children: 'children', label: 'label', disabled: '' }"
      :expand-on-click-node="false"
      :filter-node-method="handleFilter"
      highlight-current
      default-expand-all
      @node-click="handleNodeClick"
    />
  </el-card>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import DeptAPI from "@/api/system/dept-api";
import type { TreeInstance } from "element-plus";

const props = defineProps<{
  modelValue?: string | number;
}>();

const deptList = ref<OptionType[]>(); // 部门列表
const deptTreeRef = ref<TreeInstance | null>(null); // 部门树
const deptName = ref(""); // 部门名称

const emits = defineEmits<{
  "node-click": [];
  "update:modelValue": [value?: string | number];
}>();

const deptId = useVModel(props, "modelValue", emits);

watchEffect(
  () => {
    deptTreeRef.value?.filter(deptName.value);
  },
  {
    flush: "post", // watchEffect会在DOM挂载或者更新之前就会触发，此属性控制在DOM元素更新后运行
  }
);

/**
 * 部门筛选
 */
function handleFilter(value: string, data: { label?: string }) {
  if (!value) {
    return true;
  }
  return data.label?.includes(value) ?? false;
}

/** 部门树节点 Click */
function handleNodeClick(data: OptionType) {
  // 再次点击同一部门取消筛选，否则只能通过工具栏重置清空
  if (deptId.value === data.id) {
    deptId.value = undefined;
    deptTreeRef.value?.setCurrentKey(undefined);
    emits("node-click");
    return;
  }
  deptId.value = data.id;
  emits("node-click");
}

watch(
  () => props.modelValue,
  (value) => {
    if (value === undefined || value === null || value === "") {
      deptTreeRef.value?.setCurrentKey(undefined);
    }
  }
);

onBeforeMount(() => {
  DeptAPI.getOptions().then((data) => {
    deptList.value = data;
  });
});
</script>
