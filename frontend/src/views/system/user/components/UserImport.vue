<template>
  <div>
    <ProFormDrawer
      ref="importFormRef"
      v-model="visible"
      title="导入数据"
      :model="importFormData"
      :rules="importFormRules"
      :loading="uploading"
      size="600px"
      label-width="90px"
      @submit="handleUpload"
      @close="handleClose"
    >
      <el-form-item label="文件名" prop="files">
        <el-upload
          ref="uploadRef"
          v-model:file-list="importFormData.files"
          class="w-full"
          accept="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
          :drag="true"
          :limit="1"
          :auto-upload="false"
          :on-exceed="handleFileExceed"
        >
          <AppIcon name="upload" :size="38" class="el-icon--upload" />
          <div class="el-upload__text">
            将文件拖到此处，或
            <em>点击上传</em>
          </div>
          <template #tip>
            <div class="el-upload__tip">
              格式为*.xlsx，文件不超过一个
              <el-link type="primary" underline="never" @click="handleDownloadTemplate">
                <template #icon><AppIcon name="download" :size="14" /></template>
                下载模板
              </el-link>
            </div>
          </template>
        </el-upload>
      </el-form-item>

      <template #footer="{ submit, cancel }">
        <div class="dialog-footer flex justify-end gap-2">
          <el-button v-if="resultData.length > 0" type="primary" @click="handleShowResult">
            错误信息
          </el-button>
          <el-button class="ff-button-secondary" :disabled="uploading" @click="cancel">
            取 消
          </el-button>
          <el-button
            type="primary"
            class="ff-button-primary"
            :loading="uploading"
            :disabled="importFormData.files.length === 0"
            @click="submit"
          >
            确 定
          </el-button>
        </div>
      </template>
    </ProFormDrawer>

    <ProDialog
      v-model="resultVisible"
      title="导入结果"
      width="min(600px, calc(100vw - 32px))"
      :show-confirm-button="false"
      cancel-text="关闭"
    >
      <el-alert
        :title="`导入结果：成功${validCount}条，跳过${skippedCount}条，失败${invalidCount}条`"
        :type="invalidCount > 0 && validCount === 0 ? 'error' : 'warning'"
        :closable="false"
      />
      <el-table :data="resultData" style="width: 100%; max-height: 400px">
        <el-table-column prop="index" align="center" width="100" type="index" label="序号" />
        <el-table-column prop="message" label="错误信息" width="400">
          <template #default="scope">
            {{ scope.row }}
          </template>
        </el-table-column>
      </el-table>
      <template #footer="{ cancel }">
        <div class="dialog-footer">
          <el-button @click="cancel">关闭</el-button>
        </div>
      </template>
    </ProDialog>
  </div>
</template>

<script lang="ts" setup>
import AppIcon from "@/components/AppIcon/index.vue";
import ProDialog from "@/components/ProDialog/index.vue";
import ProFormDrawer from "@/components/ProFormDrawer/index.vue";
import { ElMessage, type UploadInstance, type UploadUserFile } from "element-plus";
import UserAPI from "@/api/system/user-api";
import { createLogger } from "@/utils/logger";
import { downloadEncodedFile } from "@/utils/file-download";

const userImportLogger = createLogger("UserImport");
const props = defineProps<{
  deptId?: string | number;
}>();

const emit = defineEmits<{
  "import-success": [];
}>();
const visible = defineModel("modelValue", {
  type: Boolean,
  required: true,
  default: false,
});

const resultVisible = ref(false);
const resultData = ref<string[]>([]);
const invalidCount = ref(0);
const skippedCount = ref(0);
const validCount = ref(0);
const uploading = ref(false);

const importFormRef = ref<InstanceType<typeof ProFormDrawer> | null>(null);
const uploadRef = ref<UploadInstance>();

const importFormData = reactive<{
  files: UploadUserFile[];
}>({
  files: [],
});

watch(visible, (newValue) => {
  if (newValue) {
    resultData.value = [];
    resultVisible.value = false;
    invalidCount.value = 0;
    skippedCount.value = 0;
    validCount.value = 0;
  }
});

const importFormRules = {
  files: [{ required: true, message: "文件不能为空", trigger: "blur" }],
};

// 文件超出个数限制
const handleFileExceed = () => {
  ElMessage.warning("只能上传一个文件");
};

// 下载导入模板
const handleDownloadTemplate = async () => {
  try {
    downloadEncodedFile(await UserAPI.downloadTemplate());
  } catch (error: unknown) {
    userImportLogger.error("用户导入模板下载失败:", error);
    ElMessage.error("模板下载失败");
  }
};

// 上传文件
const handleUpload = async () => {
  if (!importFormData.files.length) {
    ElMessage.warning("请选择文件");
    return;
  }

  uploading.value = true;
  resultVisible.value = false;
  resultData.value = [];
  invalidCount.value = 0;
  skippedCount.value = 0;
  validCount.value = 0;
  try {
    const result = await UserAPI.import(props.deptId, importFormData.files[0].raw as File);
    if (result.validCount > 0) {
      emit("import-success");
    }
    if (result.invalidCount > 0 || result.skippedCount > 0) {
      const summary = `成功${result.validCount}条，跳过${result.skippedCount}条，失败${result.invalidCount}条`;
      if (result.validCount > 0) {
        ElMessage.warning("部分导入成功：" + summary);
      } else if (result.invalidCount > 0) {
        ElMessage.error("导入失败：" + summary);
      } else {
        ElMessage.warning("未新增数据：" + summary);
      }
      resultVisible.value = true;
      resultData.value = result.messageList;
      invalidCount.value = result.invalidCount;
      skippedCount.value = result.skippedCount;
      validCount.value = result.validCount;
    } else if (result.validCount > 0) {
      ElMessage.success("导入成功，导入数据：" + result.validCount + "条");
      handleClose();
    } else {
      ElMessage.warning("未导入任何数据，请检查文件内容");
    }
  } catch (error: unknown) {
    userImportLogger.error("用户导入失败:", error);
    const errorMessage = error instanceof Error ? error.message : String(error);
    ElMessage.error("上传失败：" + errorMessage);
  } finally {
    uploading.value = false;
  }
};

// 显示错误信息
const handleShowResult = () => {
  resultVisible.value = true;
};

// 关闭弹窗
const handleClose = () => {
  importFormRef.value?.resetFields();
  importFormRef.value?.clearValidate();
  importFormData.files = [];
  visible.value = false;
};
</script>
