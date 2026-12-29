<template>
  <ProFormDrawer
    ref="roleFormRef"
    v-model="dialogState.visible"
    :title="dialogState.title"
    :model="formData"
    :rules="rules"
    :loading="formLoading"
    :size="drawerSize"
    label-width="100px"
    @submit="handleSubmitWrapper"
    @close="handleClose"
  >
    <el-form-item label="角色名称" prop="name">
      <el-input v-model="formData.name" placeholder="请输入角色名称" />
    </el-form-item>
    <el-form-item label="状态" prop="status">
      <el-radio-group v-model="formData.status">
        <el-radio :value="1">正常</el-radio>
        <el-radio :value="0">停用</el-radio>
      </el-radio-group>
    </el-form-item>
    <el-form-item label="是否默认" prop="isDefault">
      <el-radio-group v-model="formData.isDefault">
        <el-radio :value="1">是</el-radio>
        <el-radio :value="0">否</el-radio>
      </el-radio-group>
    </el-form-item>
    <el-form-item label="数据权限" prop="dataScope">
      <el-select v-model="formData.dataScope" placeholder="请选择数据权限" class="w-full">
        <el-option
          v-for="item in dataScopeOptions"
          :key="item.value"
          :label="item.label"
          :value="item.value"
        />
      </el-select>
    </el-form-item>
    <el-form-item v-if="formData.dataScope === DATA_SCOPE_CUSTOM" label="权限部门" prop="deptIds">
      <el-tree-select
        v-model="formData.deptIds"
        placeholder="请选择权限部门"
        :data="deptOptions"
        node-key="id"
        multiple
        filterable
        check-strictly
        :render-after-expand="false"
        class="w-full"
      />
    </el-form-item>
    <el-form-item label="排序" prop="sort">
      <el-input-number
        v-model="formData.sort"
        controls-position="right"
        :min="0"
        style="width: 100px"
      />
    </el-form-item>
    <el-form-item label="备注" prop="desc">
      <el-input v-model="formData.desc" placeholder="请输入角色备注" type="textarea" :rows="2" />
    </el-form-item>
  </ProFormDrawer>
</template>

<script setup lang="ts">
import type { FormRules } from "element-plus";
import DeptAPI from "@/api/system/dept-api";
import ProFormDrawer from "@/components/ProFormDrawer/index.vue";
import { DeviceEnum } from "@/enums/settings/device-enum";
import RoleAPI, { type RoleForm } from "@/api/system/role-api";
import { useAppStore } from "@/store/modules/app-store";

const emit = defineEmits<{
  success: [];
}>();

const appStore = useAppStore();
const roleFormRef = ref<InstanceType<typeof ProFormDrawer> | null>(null);
const formLoading = ref(false);
const deptOptions = ref<OptionType[]>();

const DATA_SCOPE_ALL = 1;
const DATA_SCOPE_SELF = 2;
const DATA_SCOPE_DEPT = 3;
const DATA_SCOPE_DEPT_AND_CHILDREN = 4;
const DATA_SCOPE_CUSTOM = 5;

const dataScopeOptions = [
  { label: "全部数据", value: DATA_SCOPE_ALL },
  { label: "仅本人数据", value: DATA_SCOPE_SELF },
  { label: "本部门数据", value: DATA_SCOPE_DEPT },
  { label: "本部门及以下数据", value: DATA_SCOPE_DEPT_AND_CHILDREN },
  { label: "自定义部门数据", value: DATA_SCOPE_CUSTOM },
];

const dialogState = reactive({
  title: "新增角色",
  visible: false,
});

// 每次打开/关闭递增，丢弃过期请求，避免快速切换时把上一单数据写进当前表单
let loadSeq = 0;

const drawerSize = computed(() => (appStore.device === DeviceEnum.DESKTOP ? "600px" : "90%"));

const formData = reactive<RoleForm>({
  sort: 1,
  status: 1,
  isDefault: 1,
  dataScope: DATA_SCOPE_ALL,
  deptIds: [],
});

const rules: FormRules = {
  name: [{ required: true, message: "请输入角色名称", trigger: "blur" }],
  status: [{ required: true, message: "请选择状态", trigger: "blur" }],
  dataScope: [{ required: true, message: "请选择数据权限", trigger: "change" }],
};

function resetFormData() {
  Object.assign(formData, {
    id: undefined,
    name: undefined,
    sort: 1,
    status: 1,
    isDefault: 1,
    dataScope: DATA_SCOPE_ALL,
    deptIds: [],
    desc: undefined,
  });
}

async function loadOptions() {
  deptOptions.value = await DeptAPI.getOptions();
}

async function openCreate() {
  const seq = ++loadSeq;
  resetFormData();
  dialogState.title = "新增角色";
  dialogState.visible = true;
  formLoading.value = true;
  try {
    await loadOptions();
    if (seq !== loadSeq || !dialogState.visible) return;
  } catch {
    // 接口层已统一提示错误，这里只负责关闭抽屉并释放加载态
    if (seq === loadSeq) {
      dialogState.visible = false;
    }
  } finally {
    if (seq === loadSeq) {
      formLoading.value = false;
    }
  }
}

async function openEdit(roleId: string) {
  const seq = ++loadSeq;
  resetFormData();
  dialogState.title = "修改角色";
  dialogState.visible = true;
  formLoading.value = true;
  try {
    await loadOptions();
    if (seq !== loadSeq || !dialogState.visible) return;
    const data = await RoleAPI.getFormData(roleId);
    if (seq !== loadSeq || !dialogState.visible) return;
    Object.assign(formData, data);
  } catch {
    // 接口层已统一提示错误，这里只负责关闭抽屉并释放加载态
    if (seq === loadSeq) {
      dialogState.visible = false;
    }
  } finally {
    if (seq === loadSeq) {
      formLoading.value = false;
    }
  }
}

function handleClose() {
  loadSeq += 1;
  dialogState.visible = false;
  formLoading.value = false;
  roleFormRef.value?.resetFields();
  roleFormRef.value?.clearValidate();
  resetFormData();
}

const handleSubmit = useDebounceFn((submitSeq: number) => {
  // 防抖窗口内抽屉可能已关闭或重开，旧提交不得再校验或请求当前表单
  if (submitSeq !== loadSeq || !dialogState.visible) {
    if (submitSeq === loadSeq) {
      formLoading.value = false;
    }
    return;
  }
  roleFormRef.value?.validate((valid: boolean) => {
    // 校验回调是异步的，期间抽屉可能已关闭或重开，过期校验结果不得再提交
    if (submitSeq !== loadSeq || !dialogState.visible) {
      if (submitSeq === loadSeq) {
        formLoading.value = false;
      }
      return;
    }
    if (!valid) {
      if (submitSeq === loadSeq) {
        formLoading.value = false;
      }
      return;
    }

    const roleId = formData.id;
    const payload: RoleForm = {
      ...toRaw(formData),
      deptIds: formData.dataScope === DATA_SCOPE_CUSTOM ? (formData.deptIds ?? []) : [],
    };
    const request = roleId ? RoleAPI.update(roleId, payload) : RoleAPI.create(payload);
    request
      .then(() => {
        ElMessage.success(roleId ? "修改成功" : "新增成功");
        emit("success");
        // 仅当仍是本次提交对应的抽屉时才关闭，避免误关期间重开的新表单
        if (submitSeq === loadSeq && dialogState.visible) {
          handleClose();
        }
      })
      .finally(() => {
        if (submitSeq === loadSeq) {
          formLoading.value = false;
        }
      });
  });
}, 300);

function handleSubmitWrapper() {
  const submitSeq = loadSeq;
  formLoading.value = true;
  handleSubmit(submitSeq);
}

defineExpose({
  openCreate,
  openEdit,
});
</script>
