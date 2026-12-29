<!-- 文件上传组件 -->
<template>
  <div>
    <el-upload
      v-model:file-list="fileList"
      :style="props.style"
      :before-upload="handleBeforeUpload"
      :http-request="handleUpload"
      :on-success="handleSuccess"
      :on-error="handleError"
      :accept="props.accept"
      :limit="props.limit"
      multiple
    >
      <!-- 上传文件按钮 -->
      <el-button type="primary" :disabled="fileList.length >= props.limit">
        {{ props.uploadBtnText }}
      </el-button>

      <!-- 文件列表 -->
      <template #file="{ file }">
        <template v-if="file.status === 'success'">
          <div class="el-upload-list__item-info">
            <a class="el-upload-list__item-name" @click="handleDownload(file)">
              <AppIcon name="file-text" :size="16" />
              <span class="el-upload-list__item-file-name">{{ file.name }}</span>
              <span class="el-icon--close" @click.stop="handleRemove(file)">
                <AppIcon name="close" :size="16" />
              </span>
            </a>
          </div>
        </template>
        <template v-else>
          <div class="el-upload-list__item-info">
            <el-progress style="display: inline-flex" :percentage="file.percentage" />
          </div>
        </template>
      </template>
    </el-upload>
  </div>
</template>
<script lang="ts" setup>
import AppIcon from "@/components/AppIcon/index.vue";
import {
  UploadRawFile,
  UploadUserFile,
  UploadFile,
  UploadFiles,
  UploadRequestOptions,
} from "element-plus";

import FileAPI from "@/api/file-api";
import { createLogger } from "@/utils/logger";
import {
  collectSuccessfulFileInfos,
  createUploadedFiles,
  isUploadBatchFinished,
  removeUploadFilesByUid,
  resolveFileDeletePath,
  type FileModel,
  type UploadedFile,
} from "./fileUploadHelpers";

const fileUploadLogger = createLogger("FileUpload");

const props = defineProps({
  /**
   * 请求携带的额外参数
   */
  data: {
    type: Object,
    default: () => {
      return {};
    },
  },
  /**
   * 上传文件的参数名
   */
  name: {
    type: String,
    default: "file",
  },
  /**
   * 文件上传数量限制
   */
  limit: {
    type: Number,
    default: 10,
  },
  /**
   * 单个文件上传大小限制(单位MB)
   */
  maxFileSize: {
    type: Number,
    default: 10,
  },
  /**
   * 上传文件类型
   */
  accept: {
    type: String,
    default: "*",
  },
  /**
   * 上传按钮文本
   */
  uploadBtnText: {
    type: String,
    default: "上传文件",
  },

  /**
   * 样式
   */
  style: {
    type: Object,
    default: () => {
      return {
        width: "300px",
      };
    },
  },
});
const modelValue = defineModel("modelValue", {
  type: [Array] as PropType<FileModel[]>,
  required: true,
  default: () => [],
});

const fileList = ref([] as UploadedFile[]);

// 监听 modelValue 转换用于显示的 fileList
watch(
  modelValue,
  (value) => {
    fileList.value = createUploadedFiles(value);
  },
  {
    immediate: true,
  }
);

/**
 * 上传前校验
 */
function handleBeforeUpload(file: UploadRawFile) {
  // 限制文件大小
  if (file.size > props.maxFileSize * 1024 * 1024) {
    ElMessage.warning("上传文件不能大于" + props.maxFileSize + "M");
    return false;
  }
  return true;
}

/*
 * 上传文件
 */
function handleUpload(options: UploadRequestOptions) {
  return new Promise((resolve, reject) => {
    const file = options.file;
    const formData = new FormData();
    formData.append(props.name, file);

    // 处理附加参数
    Object.keys(props.data).forEach((key) => {
      formData.append(key, props.data[key]);
    });
    FileAPI.upload(
      formData,
      (percent) => {
        const uid = file.uid;
        const fileItem = fileList.value.find((file) => file.uid === uid);
        if (fileItem) {
          fileItem.percentage = percent;
        }
      },
      // 错误提示统一由 onError 收口，避免拦截器与组件重复弹错
      { skipErrorMessage: true }
    )
      .then((res) => {
        resolve(res);
      })
      .catch((err) => {
        reject(err);
      });
  });
}

// 批次全部进入 success/fail 后才收口：成功项写回 modelValue，失败项从列表移除
function finalizeUploadBatch(files: UploadFiles) {
  if (!isUploadBatchFinished(files)) return;
  const { fileInfos, failedUids, uploadedPathsByUid } = collectSuccessfulFileInfos(files);
  fileList.value.forEach((file) => {
    file.path = uploadedPathsByUid.get(file.uid) ?? file.path;
  });
  // 失败上传从 fileList 删除，不展示。
  fileList.value = removeUploadFilesByUid(fileList.value, failedUids);
  if (fileInfos.length > 0) {
    modelValue.value = [...modelValue.value, ...fileInfos];
  }
}

/**
 * 上传成功
 */
const handleSuccess = (_response: unknown, _uploadFile: UploadFile, files: UploadFiles) => {
  ElMessage.success("上传成功");
  finalizeUploadBatch(files);
};

/**
 * 上传失败
 */
const handleError = (error: unknown, _uploadFile: UploadFile, files: UploadFiles) => {
  fileUploadLogger.error("文件上传失败:", error);
  ElMessage.error("上传失败");
  finalizeUploadBatch(files);
};

/**
 * 删除文件
 */
function handleRemove(file: UploadedFile) {
  const filePath = resolveFileDeletePath(file, modelValue.value);
  if (!filePath) {
    ElMessage.warning("缺少文件路径，无法删除");
    return;
  }
  FileAPI.delete(filePath)
    .then(() => {
      modelValue.value = modelValue.value.filter((item) => {
        return item.path !== filePath && item.url !== file.url;
      });
    })
    .catch((error) => {
      fileUploadLogger.error("删除文件失败:", error);
    });
}

/**
 * 下载文件
 */
function handleDownload(file: UploadUserFile) {
  const { url, name } = file;
  if (url) {
    FileAPI.download(url, name);
  }
}
</script>
<style lang="scss" scoped>
.el-upload-list__item .el-icon--close {
  position: absolute;
  top: 50%;
  right: 5px;
  color: var(--el-text-color-regular);
  cursor: pointer;
  opacity: 0.75;
  transform: translateY(-50%);
  transition: opacity var(--el-transition-duration);
}

:deep(.el-upload-list) {
  margin: 0;
}

:deep(.el-upload-list__item) {
  margin: 0;
}
</style>
