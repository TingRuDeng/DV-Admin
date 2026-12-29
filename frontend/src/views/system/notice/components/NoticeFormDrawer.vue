<template>
  <ProFormDrawer
    ref="noticeFormRef"
    v-model="dialogState.visible"
    :title="dialogState.title"
    :model="formData"
    :rules="rules"
    :loading="formLoading"
    size="80%"
    label-width="100px"
    @close="handleClose"
    @submit="handleSubmitWrapper"
  >
    <el-form-item label="通知标题" prop="title">
      <el-input v-model="formData.title" placeholder="通知标题" clearable />
    </el-form-item>

    <el-form-item label="通知类型" prop="type">
      <el-select v-model="formData.type" placeholder="请选择通知类型" clearable>
        <el-option
          v-for="option in NOTICE_TYPE_OPTIONS"
          :key="option.value"
          :label="option.label"
          :value="option.value"
        />
      </el-select>
    </el-form-item>
    <el-form-item label="通知等级" prop="level">
      <el-select v-model="formData.level" placeholder="请选择通知等级" clearable>
        <el-option
          v-for="option in NOTICE_LEVEL_OPTIONS"
          :key="option.value"
          :label="option.label"
          :value="option.value"
        />
      </el-select>
    </el-form-item>
    <el-form-item label="目标类型" prop="targetType">
      <el-radio-group v-model="formData.targetType">
        <el-radio :value="1">全体</el-radio>
        <el-radio :value="2">指定</el-radio>
      </el-radio-group>
    </el-form-item>
    <el-form-item v-if="formData.targetType == 2" label="指定用户" prop="targetUserIds">
      <el-select
        ref="userSelectRef"
        v-model="formData.targetUserIds"
        multiple
        filterable
        :filter-method="handleUserFilter"
        placeholder="请选择指定用户"
        class="w-full"
        @visible-change="handleUserVisibleChange"
        @keydown.capture="handleUserSelectKeydown"
      >
        <el-option
          v-for="item in filteredUserOptions"
          :key="item.id"
          :label="item.label"
          :value="item.id"
        />
      </el-select>
    </el-form-item>
    <el-form-item label="通知内容" prop="content">
      <WangEditor v-if="dialogState.visible" v-model="formData.content" />
    </el-form-item>
  </ProFormDrawer>
</template>

<script setup lang="ts">
import type { ElSelect, FormRules } from "element-plus";
import { defineAsyncComponent } from "vue";
import ProFormDrawer from "@/components/ProFormDrawer/index.vue";
import NoticeAPI, { type NoticeForm } from "@/api/system/notice-api";
import UserAPI, { type UserOption } from "@/api/system/user-api";
import { NOTICE_LEVEL_OPTIONS, NOTICE_TYPE_OPTIONS } from "@/constants/notice-options";
import { filterUserOptions } from "@/utils/user-search";

const emit = defineEmits<{
  success: [];
}>();

const WangEditor = defineAsyncComponent(() => import("@/components/WangEditor/index.vue"));

const noticeFormRef = ref<InstanceType<typeof ProFormDrawer> | null>(null);
const userSelectRef = ref<InstanceType<typeof ElSelect> | null>(null);
const formLoading = ref(false);
// 接口返回的启用候选；编辑态历史收件人单独记录，按当前选中值动态生成占位项。
const activeUserOptions = ref<UserOption[]>([]);
const preservedUserIds = ref<number[]>([]);
const userFilterQuery = ref("");

let loadSeq = 0;

const dialogState = reactive({
  title: "新增公告",
  visible: false,
});

const formData = reactive<NoticeForm>({
  level: "L",
  targetType: 1,
});

const userOptions = computed<UserOption[]>(() => {
  const activeIds = new Set(activeUserOptions.value.map((item) => String(item.id)));
  const selectedIds = new Set(normalizeUserIds(formData.targetUserIds).map((id) => String(id)));
  const missingOptions = preservedUserIds.value
    .filter((id) => selectedIds.has(String(id)) && !activeIds.has(String(id)))
    .map((id) => ({
      id,
      value: id,
      label: `用户 ${id}`,
      username: "",
      namePinyin: "",
      namePinyinInitials: "",
    }));
  return [...activeUserOptions.value, ...missingOptions];
});

const filteredUserOptions = computed(() =>
  filterUserOptions(userOptions.value, userFilterQuery.value)
);

const rules: FormRules = {
  title: [{ required: true, message: "请输入通知标题", trigger: "blur" }],
  content: [
    {
      required: true,
      message: "请输入通知内容",
      trigger: "blur",
      validator: (_rule: unknown, value: unknown, callback: (error?: Error) => void) => {
        const html = typeof value === "string" ? value : "";
        // 富文本里只有图片/视频/音频/表格也算有效内容；纯空白和 &nbsp; 占位视为空
        const hasMedia = /<(img|video|audio|table)\b/i.test(html);
        const plainText = html
          .replace(/&nbsp;|&#160;/gi, " ")
          .replace(/<[^>]+>/g, "")
          .trim();
        if (!hasMedia && !plainText) {
          callback(new Error("请输入通知内容"));
          return;
        }
        callback();
      },
    },
  ],
  type: [{ required: true, message: "请选择通知类型", trigger: "change" }],
};

function resetFormData() {
  loadSeq += 1;
  activeUserOptions.value = [];
  preservedUserIds.value = [];
  userFilterQuery.value = "";
  Object.assign(formData, {
    id: undefined,
    title: undefined,
    content: undefined,
    type: undefined,
    level: "L",
    targetType: 1,
    targetUserIds: [],
  });
}

function normalizeUserIds(value: NoticeForm["targetUserIds"]): number[] {
  const rawIds: unknown[] = Array.isArray(value)
    ? value
    : typeof value === "string"
      ? value.split(",")
      : [];
  return rawIds
    .map((id) => (typeof id === "string" ? id.trim() : id))
    .filter((id): id is string | number => id !== "" && id !== null && id !== undefined)
    .map((id) => Number(id))
    .filter((id) => Number.isFinite(id));
}

async function loadUserOptions(preservedIds: number[] = [], seq = loadSeq) {
  const options = await UserAPI.getOptions();
  if (seq !== loadSeq) {
    return;
  }
  activeUserOptions.value = options;
  preservedUserIds.value = preservedIds;
}

function handleUserFilter(query: string) {
  userFilterQuery.value = query;
}

function handleUserVisibleChange(visible: boolean) {
  if (!visible) {
    userFilterQuery.value = "";
  }
}

function handleUserSelectKeydown(event: KeyboardEvent) {
  if (event.key !== "Escape") {
    return;
  }
  event.preventDefault();
  event.stopPropagation();
  userFilterQuery.value = "";
  userSelectRef.value?.blur();
}

async function openCreate() {
  resetFormData();
  const seq = loadSeq;
  dialogState.title = "新增公告";
  dialogState.visible = true;
  formLoading.value = true;
  try {
    await loadUserOptions([], seq);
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

async function openEdit(id: string) {
  resetFormData();
  const seq = loadSeq;
  dialogState.title = "修改公告";
  dialogState.visible = true;
  formLoading.value = true;
  try {
    const data = await NoticeAPI.getFormData(id);
    if (seq !== loadSeq || !dialogState.visible) return;
    const targetUserIds = normalizeUserIds(data.targetUserIds);
    Object.assign(formData, data, {
      targetUserIds,
    });
    await loadUserOptions(targetUserIds, seq);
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

function handleClose() {
  loadSeq += 1;
  dialogState.visible = false;
  formLoading.value = false;
  noticeFormRef.value?.resetFields();
  noticeFormRef.value?.clearValidate();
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
  noticeFormRef.value?.validate((valid: boolean) => {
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

    const noticeId = formData.id;
    const request = noticeId ? NoticeAPI.update(noticeId, formData) : NoticeAPI.create(formData);
    request
      .then(() => {
        ElMessage.success(noticeId ? "修改成功" : "新增成功");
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
