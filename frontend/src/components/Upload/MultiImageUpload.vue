<!-- 图片上传组件 -->
<template>
  <el-upload
    v-model:file-list="fileList"
    list-type="picture-card"
    :before-upload="handleBeforeUpload"
    :before-remove="handleBeforeRemove"
    :http-request="handleUpload"
    :on-success="handleSuccess"
    :on-error="handleError"
    :on-exceed="handleExceed"
    :accept="props.accept"
    :limit="props.limit"
    multiple
  >
    <AppIcon name="plus" :size="22" />
    <template #file="{ file }">
      <div style="width: 100%">
        <img class="el-upload-list__item-thumbnail" :src="file.url" />
        <span class="el-upload-list__item-actions">
          <!-- 预览 -->
          <span class="multi-image-upload__preview" @click="handlePreviewImage(file)">
            <AppIcon name="zoom-in" :size="18" />
          </span>
          <!-- 删除 -->
          <span class="multi-image-upload__remove" @click="handleRemove(file)">
            <AppIcon name="delete" :size="18" />
          </span>
        </span>
      </div>
    </template>
  </el-upload>

  <el-image-viewer
    v-if="previewVisible"
    ref="imageViewerRef"
    :zoom-rate="1.2"
    :initial-index="previewImageIndex"
    :url-list="previewImageUrls"
    @close="handlePreviewClose"
    @switch="handlePreviewSwitch"
  />
</template>
<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import { nextTick } from "vue";
import { genFileId } from "element-plus";
import type { UploadFile, UploadRawFile, UploadRequestOptions, UploadUserFile } from "element-plus";
import FileAPI, { FileInfo } from "@/api/file-api";
import { getUploadErrorMessage } from "@/components/Upload/uploadError";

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
   * 单个文件的最大允许大小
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
    default: "image/*", //  默认支持所有图片格式 ，如果需要指定格式，格式如下：'.png,.jpg,.jpeg,.gif,.bmp'
  },
});

type UploadedImageFile = UploadUserFile & { path?: string };

const modelValue = defineModel("modelValue", {
  type: [Array] as PropType<string[]>,
  default: () => [],
});

const fileList = ref<UploadedImageFile[]>([]);
const previewVisible = ref(false);
const previewImageIndex = ref(0);
const previewFileUid = ref<number | null>(null);
const imageViewerRef = ref<{ setActiveItem?: (index: number) => void } | null>(null);

// 上传中的 uid 与已取消的 uid 分开跟踪，迟到回调据此决定是否复活条目。
const uploadingUids = new Set<number>();
const cancelledUids = new Set<number>();
const pendingDeleteUids = new Set<number>();
let isUnmounted = false;

function isBlobUrl(url?: string) {
  return typeof url === "string" && url.startsWith("blob:");
}

function releaseBlobUrl(url?: string) {
  if (isBlobUrl(url)) {
    URL.revokeObjectURL(url as string);
  }
}

function isCompletedRemoteFile(file: UploadedImageFile) {
  return file.status === "success" && typeof file.url === "string" && !isBlobUrl(file.url);
}

const completedRemoteFiles = computed(() => fileList.value.filter(isCompletedRemoteFile));
const previewImageUrls = computed(() =>
  completedRemoteFiles.value.map((file) => file.url as string)
);

function syncModelValueFromCompletedFiles() {
  modelValue.value = [...previewImageUrls.value];
}

function findFileByUid(uid?: number) {
  if (uid === undefined) {
    return undefined;
  }
  return fileList.value.find((file) => file.uid === uid);
}

function removeFileByUid(uid: number, releaseBlob = true) {
  const index = fileList.value.findIndex((file) => file.uid === uid);
  if (index === -1) {
    return false;
  }
  if (releaseBlob) {
    releaseBlobUrl(fileList.value[index].url);
  }
  fileList.value.splice(index, 1);
  return true;
}

function createHistoryFile(url: string): UploadedImageFile {
  return {
    uid: genFileId(),
    name: url.split("/").pop() || "image",
    url,
    status: "success",
  };
}

/**
 * 外部 modelValue 是已完成远端图的投影；内容一致时保留现有 uid、path 与在途项。
 */
watch(
  modelValue,
  (value) => {
    const incomingUrls = Array.isArray(value)
      ? value.filter((url): url is string => typeof url === "string" && url.length > 0)
      : [];
    const currentUrls = previewImageUrls.value;
    const isSameProjection =
      incomingUrls.length === currentUrls.length &&
      incomingUrls.every((url, index) => url === currentUrls[index]);
    if (isSameProjection) {
      return;
    }

    const reusableFiles = new Map<string, UploadedImageFile>();
    for (const file of completedRemoteFiles.value) {
      reusableFiles.set(file.url as string, file);
    }
    const nextCompletedFiles = incomingUrls.map((url) => {
      const reusable = reusableFiles.get(url);
      if (reusable) {
        reusableFiles.delete(url);
        return reusable;
      }
      return createHistoryFile(url);
    });
    const inFlightFiles = fileList.value.filter(
      (file) =>
        uploadingUids.has(file.uid as number) ||
        file.status === "uploading" ||
        file.status === "ready"
    );
    fileList.value = [...nextCompletedFiles, ...inFlightFiles];
  },
  { immediate: true, deep: true }
);

async function deleteRemoteFile(file: UploadedImageFile) {
  const uid = file.uid as number;
  const filePath = file.path as string;
  pendingDeleteUids.add(uid);
  try {
    await FileAPI.delete(filePath, { skipErrorMessage: true });
    removeFileByUid(uid);
    syncModelValueFromCompletedFiles();
  } catch (error) {
    if (!isUnmounted) {
      ElMessage.error("删除失败: " + getUploadErrorMessage(error));
    }
  } finally {
    pendingDeleteUids.delete(uid);
  }
}

function cancelInFlightFile(file: UploadedImageFile) {
  const uid = file.uid as number;
  cancelledUids.add(uid);
  uploadingUids.delete(uid);
  removeFileByUid(uid);
  syncModelValueFromCompletedFiles();
}

/**
 * 鼠标删除与键盘 before-remove 汇入同一个按 uid 处理的删除入口。
 */
function handleRemove(file: UploadedImageFile) {
  const targetFile = findFileByUid(file.uid) ?? file;
  const uid = targetFile.uid;
  if (uid === undefined || pendingDeleteUids.has(uid)) {
    return;
  }

  if (!isCompletedRemoteFile(targetFile)) {
    cancelInFlightFile(targetFile);
    return;
  }

  if (!targetFile.path) {
    ElMessage.warning("缺少文件路径，无法删除");
    return;
  }

  void deleteRemoteFile(targetFile);
}

function handleBeforeRemove(uploadFile: UploadFile) {
  handleRemove(uploadFile);
  return false;
}

/**
 * 上传前校验
 */
function handleBeforeUpload(file: UploadRawFile) {
  // 校验文件类型：虽然 accept 属性限制了用户在文件选择器中可选的文件类型，但仍需在上传时再次校验文件实际类型，确保符合 accept 的规则
  const acceptTypes = props.accept.split(",").map((type) => type.trim());

  // 检查文件格式是否符合 accept
  const isValidType = acceptTypes.some((type) => {
    if (type === "image/*") {
      // 如果是 image/*，检查 MIME 类型是否以 "image/" 开头
      return file.type.startsWith("image/");
    } else if (type.startsWith(".")) {
      // 如果是扩展名 (.png, .jpg)，检查文件名是否以指定扩展名结尾
      return file.name.toLowerCase().endsWith(type);
    } else {
      // 如果是具体的 MIME 类型 (image/png, image/jpeg)，检查是否完全匹配
      return file.type === type;
    }
  });

  if (!isValidType) {
    ElMessage.warning(`上传文件的格式不正确，仅支持：${props.accept}`);
    return false;
  }

  // 限制文件大小
  if (file.size > props.maxFileSize * 1024 * 1024) {
    ElMessage.warning("上传图片不能大于" + props.maxFileSize + "M");
    return false;
  }
  return true;
}

function clearUploadTracking(uid: number) {
  uploadingUids.delete(uid);
  cancelledUids.delete(uid);
}

function cleanupCancelledUpload(uid: number, filePath?: string) {
  if (!filePath) {
    return;
  }
  FileAPI.delete(filePath, { skipErrorMessage: true }).catch((error) => {
    if (!isUnmounted) {
      ElMessage.error("清理已取消上传失败: " + getUploadErrorMessage(error));
    }
  });
}

/*
 * 上传文件
 */
function handleUpload(options: UploadRequestOptions) {
  const file = options.file;
  const uid = file.uid;
  uploadingUids.add(uid);

  return new Promise((resolve, reject) => {
    const formData = new FormData();
    formData.append(props.name, file);

    // 处理附加参数
    Object.keys(props.data).forEach((key) => {
      formData.append(key, props.data[key]);
    });

    FileAPI.upload(formData, undefined, { skipErrorMessage: true })
      .then((data) => {
        if (cancelledUids.has(uid) || isUnmounted) {
          cleanupCancelledUpload(uid, data.path);
          resolve(data);
          queueMicrotask(() => clearUploadTracking(uid));
          return;
        }
        resolve(data);
      })
      .catch((error) => {
        if (cancelledUids.has(uid) || isUnmounted) {
          reject(error);
          queueMicrotask(() => clearUploadTracking(uid));
          return;
        }
        reject(error);
      });
  });
}

/**
 * 上传文件超出限制
 */
function handleExceed() {
  ElMessage.warning("最多只能上传" + props.limit + "张图片");
}

/**
 * 上传成功回调
 */
const handleSuccess = (fileInfo: FileInfo, uploadFile: UploadFile) => {
  const uid = uploadFile.uid;
  if (isUnmounted || cancelledUids.has(uid)) {
    clearUploadTracking(uid);
    return;
  }

  const targetFile = fileList.value.find((item) => item.uid === uploadFile.uid);
  if (!targetFile) {
    uploadingUids.delete(uid);
    return;
  }

  uploadingUids.delete(uid);
  releaseBlobUrl(targetFile.url);
  targetFile.url = fileInfo.url;
  targetFile.path = fileInfo.path;
  targetFile.status = "success";
  ElMessage.success("上传成功");
  syncModelValueFromCompletedFiles();
};

/**
 * 上传失败回调
 */
const handleError = (error: unknown, uploadFile: UploadFile) => {
  const uid = uploadFile.uid;
  if (isUnmounted || cancelledUids.has(uid)) {
    clearUploadTracking(uid);
    return;
  }
  uploadingUids.delete(uid);
  releaseBlobUrl(uploadFile.url);
  removeFileByUid(uid, false);
  ElMessage.error("上传失败: " + getUploadErrorMessage(error));
};

/**
 * 预览图片
 */
const handlePreviewImage = (file: UploadedImageFile) => {
  const index = completedRemoteFiles.value.findIndex((item) => item.uid === file.uid);
  if (index === -1) {
    return;
  }
  previewFileUid.value = file.uid as number;
  previewImageIndex.value = index;
  previewVisible.value = true;
};

function handlePreviewSwitch(index: number) {
  const file = completedRemoteFiles.value[index];
  if (!file) {
    return;
  }
  previewImageIndex.value = index;
  previewFileUid.value = file.uid as number;
}

/**
 * 关闭预览
 */
const handlePreviewClose = () => {
  previewVisible.value = false;
  previewFileUid.value = null;
};

watch([completedRemoteFiles, previewVisible], async () => {
  if (!previewVisible.value) {
    return;
  }
  const index = completedRemoteFiles.value.findIndex((file) => file.uid === previewFileUid.value);
  if (index === -1) {
    handlePreviewClose();
    return;
  }
  if (index === previewImageIndex.value) {
    return;
  }
  previewImageIndex.value = index;
  await nextTick();
  imageViewerRef.value?.setActiveItem?.(index);
});

onBeforeUnmount(() => {
  isUnmounted = true;
  fileList.value.forEach((file) => releaseBlobUrl(file.url));
});
</script>
<style lang="scss" scoped></style>
