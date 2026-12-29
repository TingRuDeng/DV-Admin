<template>
  <DataPanel :title="title">
    <template v-if="$slots.actions" #actions>
      <slot name="actions" />
    </template>

    <div class="ff-table-wrap">
      <el-table
        ref="elTableRef"
        v-loading="loadingProxy"
        :data="dataProxy"
        :row-key="rowKey"
        highlight-current-row
        class="ff-table"
        :class="{ 'ff-table--sticky-x': enableStickyHorizontalScrollbar }"
        v-bind="$attrs"
        :scrollbar-tabindex="resolvedScrollbarTabindex"
        @selection-change="handleSelectionChange"
      >
        <slot />
        <template v-if="$slots.empty" #empty>
          <slot name="empty" />
        </template>
      </el-table>
    </div>

    <template #footer>
      <slot name="footer">
        <Pagination
          v-if="showPagination && totalProxy > 0"
          v-model:page="pageProxy"
          v-model:limit="limitProxy"
          :total="totalProxy"
          @pagination="handlePagination"
        />
      </slot>
    </template>
  </DataPanel>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useAttrs, watch } from "vue";
import type { TableInstance } from "element-plus";
import DataPanel from "@/components/DataPanel/index.vue";
import Pagination from "@/components/Pagination/index.vue";
import type { ProTableExpose, ProTablePaginationPayload, ProTableRequestResult } from "./types";
import { trackTextInputEvents } from "./text-input-debounce";

defineOptions({
  inheritAttrs: false,
});

// 快请求不展示 loading 遮罩，超过该阈值才点亮，避免表格闪烁。
const LOADING_INDICATOR_DELAY = 120;

const props = withDefaults(
  defineProps<{
    // 可选：传入时单独使用 ProTable 仍会渲染标题；管理页由外壳面包屑承担标题
    title?: string;
    data?: unknown[];
    total?: number;
    page?: number;
    limit?: number;
    loading?: boolean;
    request?: (params: Record<string, unknown>) => Promise<ProTableRequestResult<unknown>>;
    params?: Record<string, unknown>;
    immediate?: boolean;
    rowKey?: string | ((row: unknown) => string);
    showPagination?: boolean;
    // 普通文本输入的自动刷新防抖；下拉、日期、清空与显式 reload 不受影响。
    debounceMs?: number;
    // 可选：无固定高度且非原生滚动条时，让横向滚动条吸底并可通过键盘聚焦
    stickyHorizontalScrollbar?: boolean;
  }>(),
  {
    data: () => [],
    total: 0,
    page: 1,
    limit: 10,
    loading: false,
    params: () => ({}),
    immediate: true,
    rowKey: "id",
    showPagination: true,
    debounceMs: 280,
    stickyHorizontalScrollbar: false,
  }
);

const emit = defineEmits<{
  "update:page": [value: number];
  "update:limit": [value: number];
  pagination: [payload: ProTablePaginationPayload];
  selectionChange: [value: unknown[]];
}>();

const innerLoading = ref(false);
const innerData = ref<unknown[]>([]);
const innerTotal = ref(0);
const innerPage = ref(props.page);
const innerLimit = ref(props.limit);

const elTableRef = ref<TableInstance | null>(null);

const isRequestMode = computed(() => typeof props.request === "function");
const loadingProxy = computed(() => (isRequestMode.value ? innerLoading.value : props.loading));
const dataProxy = computed(() => (isRequestMode.value ? innerData.value : props.data));
const totalProxy = computed(() => (isRequestMode.value ? innerTotal.value : props.total));

const attrs = useAttrs();

// 空字符串在模板里常被用来表示“开启”，因此只有 undefined 与 "" 不算固定高度。
function hasAttrValue(value: unknown) {
  return value !== undefined && value !== "";
}

const hasFixedHeight = computed(
  () =>
    hasAttrValue(attrs.height) || hasAttrValue(attrs["max-height"]) || hasAttrValue(attrs.maxHeight)
);

const usesNativeScrollbar = computed(() => {
  const values = [attrs["native-scrollbar"], attrs.nativeScrollbar];
  return values.some((value) => value === "" || Boolean(value));
});

const enableStickyHorizontalScrollbar = computed(
  () =>
    Boolean(props.stickyHorizontalScrollbar) &&
    dataProxy.value.length > 0 &&
    !hasFixedHeight.value &&
    !usesNativeScrollbar.value
);

// 调用方显式传入时原样保留（含 kebab / camel 两种写法），否则仅在吸底启用时开放键盘焦点。
const resolvedScrollbarTabindex = computed<string | number | undefined>(() => {
  const kebabValue = attrs["scrollbar-tabindex"] as string | number | undefined;
  const camelValue = attrs.scrollbarTabindex as string | number | undefined;
  if (kebabValue !== undefined) {
    return kebabValue;
  }
  if (camelValue !== undefined) {
    return camelValue;
  }
  return enableStickyHorizontalScrollbar.value ? 0 : undefined;
});

const pageProxy = computed({
  get: () => (isRequestMode.value ? innerPage.value : props.page),
  set: (value: number) => {
    if (isRequestMode.value) {
      innerPage.value = value;
      return;
    }
    emit("update:page", value);
  },
});
const limitProxy = computed({
  get: () => (isRequestMode.value ? innerLimit.value : props.limit),
  set: (value: number) => {
    if (isRequestMode.value) {
      innerLimit.value = value;
      return;
    }
    emit("update:limit", value);
  },
});

// 同一事件循环内的多次自动刷新只保留一笔请求；resetPage 一旦为 true 不会被后续调用降级。
let pendingAutoReload: boolean | undefined;
let requestSequence = 0;
let loadingTimer: ReturnType<typeof setTimeout> | undefined;
let debounceTimer: ReturnType<typeof setTimeout> | undefined;
let imePendingRefresh = false;
let unmounted = false;
const textInputTracker = trackTextInputEvents();

function cancelDebouncedReload() {
  if (debounceTimer !== undefined) {
    clearTimeout(debounceTimer);
    debounceTimer = undefined;
  }
}

function scheduleDebouncedReload() {
  cancelDebouncedReload();
  if (props.debounceMs <= 0) {
    queueAutoReload(true);
    return;
  }
  debounceTimer = setTimeout(() => {
    debounceTimer = undefined;
    if (unmounted) {
      return;
    }
    if (textInputTracker.isComposing()) {
      imePendingRefresh = true;
      return;
    }
    queueAutoReload(true);
  }, props.debounceMs);
}

const releaseCompositionEnd = textInputTracker.onCompositionEnd(() => {
  if (unmounted || !imePendingRefresh || !isRequestMode.value || !props.immediate) {
    return;
  }
  imePendingRefresh = false;
  scheduleDebouncedReload();
});

function getErrorStatus(error: unknown): number | undefined {
  if (!error || typeof error !== "object") return undefined;
  const candidate = error as { status?: number; response?: { status?: number } };
  return candidate.status ?? candidate.response?.status;
}

async function runReload(resetPage: boolean, allowPageRecovery: boolean = true) {
  if (!props.request) {
    return;
  }

  if (resetPage) {
    innerPage.value = 1;
  }

  const sequence = ++requestSequence;
  if (loadingTimer !== undefined) {
    clearTimeout(loadingTimer);
  }
  // 遮罩已显示时由新请求无缝接管，避免连续慢请求之间闪烁。
  if (!innerLoading.value) {
    loadingTimer = setTimeout(() => {
      loadingTimer = undefined;
      if (sequence === requestSequence) {
        innerLoading.value = true;
      }
    }, LOADING_INDICATOR_DELAY);
  }

  try {
    const requestParams = {
      ...(props.params ?? {}),
      pageNum: innerPage.value,
      pageSize: innerLimit.value,
    };
    const result = await props.request(requestParams);
    // 过期请求只丢弃自身结果，不能影响更新请求的 loading 与数据。
    if (sequence !== requestSequence) {
      return;
    }
    const total = Number(result?.total ?? 0);
    if (total === 0) {
      // 空结果时页码归位，避免停留在已无数据的页
      innerPage.value = 1;
    } else {
      const lastPage = Math.max(1, Math.ceil(total / innerLimit.value));
      if (innerPage.value > lastPage) {
        // 总数缩水后钳制到末页，并在同一请求周期内重拉一次
        innerPage.value = lastPage;
        if (allowPageRecovery) {
          await runReload(false, false);
          return;
        }
      }
    }
    innerData.value = result?.list ?? [];
    innerTotal.value = total;
  } catch (error) {
    if (
      sequence === requestSequence &&
      allowPageRecovery &&
      innerPage.value > 1 &&
      getErrorStatus(error) === 404
    ) {
      // 末页数据被删空后接口可能返回 404，回退到第 1 页重拉一次
      innerPage.value = 1;
      await runReload(false, false);
      return;
    }
    throw error;
  } finally {
    if (sequence === requestSequence) {
      if (loadingTimer !== undefined) {
        clearTimeout(loadingTimer);
        loadingTimer = undefined;
      }
      innerLoading.value = false;
    }
  }
}

function queueAutoReload(resetPage: boolean) {
  pendingAutoReload = pendingAutoReload === true ? true : resetPage;
  queueMicrotask(() => {
    if (pendingAutoReload === undefined) {
      return;
    }
    const shouldReset = pendingAutoReload;
    pendingAutoReload = undefined;
    // 请求失败由调用方/页面消费，自动刷新只需避免未捕获拒绝。
    void runReload(shouldReset).catch(() => undefined);
  });
}

async function reload(resetPage: boolean = false) {
  // 显式刷新接管同一事件循环内的自动刷新，保证 resetFields + reload(true) 只发一笔请求。
  cancelDebouncedReload();
  imePendingRefresh = false;
  pendingAutoReload = undefined;
  await runReload(resetPage);
}

function handleSelectionChange(value: unknown[]) {
  emit("selectionChange", value);
}

function handlePagination(payload: ProTablePaginationPayload) {
  if (isRequestMode.value) {
    void reload().catch(() => undefined);
  }
  emit("pagination", payload);
}

watch(
  () => props.page,
  (value) => {
    if (isRequestMode.value) {
      innerPage.value = value;
    }
  }
);

watch(
  () => props.limit,
  (value) => {
    if (isRequestMode.value) {
      innerLimit.value = value;
    }
  }
);

watch(
  [isRequestMode, () => props.request],
  () => {
    if (!isRequestMode.value || !props.immediate) {
      return;
    }
    queueAutoReload(false);
  },
  { immediate: true, flush: "sync" }
);

watch(
  () => props.params,
  () => {
    if (!isRequestMode.value || !props.immediate) {
      return;
    }
    if (textInputTracker.isComposing()) {
      cancelDebouncedReload();
      imePendingRefresh = true;
      return;
    }
    if (
      (textInputTracker.isTextInputEvent() || textInputTracker.isCompositionEnding()) &&
      props.debounceMs > 0
    ) {
      imePendingRefresh = false;
      scheduleDebouncedReload();
      return;
    }
    imePendingRefresh = false;
    cancelDebouncedReload();
    queueAutoReload(true);
  },
  { deep: true, flush: "sync" }
);

onBeforeUnmount(() => {
  unmounted = true;
  imePendingRefresh = false;
  cancelDebouncedReload();
  releaseCompositionEnd();
  textInputTracker.release();
  pendingAutoReload = undefined;
  requestSequence += 1;
  if (loadingTimer !== undefined) {
    clearTimeout(loadingTimer);
    loadingTimer = undefined;
  }
});

defineExpose<ProTableExpose>({
  reload,
  getTableRef: () => elTableRef.value,
});
</script>
