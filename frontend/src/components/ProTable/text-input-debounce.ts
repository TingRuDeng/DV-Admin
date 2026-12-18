/**
 * 识别普通文本输入事件与中文输入法组合态，供自动筛选防抖复用。
 *
 * 只在 document 捕获阶段按引用计数注册监听：捕获早于 v-model 更新，
 * Vue 的同步 watch 才能判断本次参数变化是否来源于文本键入。
 */

export interface TextInputEventTracker {
  /** 当前是否处于普通文本 input 事件的同步调用栈内。 */
  isTextInputEvent: () => boolean;
  /** 当前是否处于 IME 组合输入态。 */
  isComposing: () => boolean;
  /** 当前目标是否处于 IME 组合输入态（按输入元素隔离）。 */
  isTextInputComposing: () => boolean;
  /** 当前是否处于 compositionend 事件派发栈内（部分组件会在此同步写回模型）。 */
  isCompositionEnding: () => boolean;
  /** 订阅组合结束事件，返回取消订阅函数。 */
  onCompositionEnd: (listener: () => void) => () => void;
  /** 释放当前实例对 document 监听与订阅的引用。 */
  release: () => void;
}

const EXCLUDED_SELECTOR = ".el-select, .el-cascader, .el-date-editor";
const EXCLUDED_INPUT_TYPES = new Set([
  "checkbox",
  "radio",
  "button",
  "submit",
  "reset",
  "file",
  "hidden",
  "range",
  "color",
]);

let listenerRefCount = 0;
let activeTextInputEvents = 0;
let activeCompositionEndEvents = 0;
let activeInputTarget: HTMLElement | null = null;
const composingTargets = new Set<HTMLElement>();
const compositionEndListeners = new Set<() => void>();
let detachDocumentListeners: (() => void) | undefined;

function getTextInputControl(target: EventTarget | null): HTMLElement | null {
  if (typeof HTMLInputElement !== "undefined" && target instanceof HTMLInputElement) {
    if (EXCLUDED_INPUT_TYPES.has((target.type || "text").toLowerCase())) {
      return null;
    }
    return target.closest(EXCLUDED_SELECTOR) ? null : target;
  }
  if (typeof HTMLTextAreaElement !== "undefined" && target instanceof HTMLTextAreaElement) {
    return target.closest(EXCLUDED_SELECTOR) ? null : target;
  }
  return null;
}

function pruneDisconnectedComposingTargets() {
  for (const target of composingTargets) {
    if (!target.isConnected) {
      composingTargets.delete(target);
    }
  }
}

function isTextInputComposing(): boolean {
  pruneDisconnectedComposingTargets();
  if (activeInputTarget) {
    return composingTargets.has(activeInputTarget);
  }
  return composingTargets.size > 0;
}

function handleInput(event: Event) {
  pruneDisconnectedComposingTargets();
  const target = getTextInputControl(event.target);
  if (!target) {
    return;
  }
  activeInputTarget = target;
  activeTextInputEvents += 1;
  // 事件派发过程中的 v-model 更新与同步 watch 完成后，再退出文本输入上下文。
  queueMicrotask(() => {
    activeTextInputEvents = Math.max(0, activeTextInputEvents - 1);
    if (activeTextInputEvents === 0) {
      activeInputTarget = null;
    }
  });
}

function handleCompositionStart(event: Event) {
  const target = getTextInputControl(event.target);
  if (!target) {
    return;
  }
  pruneDisconnectedComposingTargets();
  composingTargets.add(target);
}

function handleCompositionEnd(event: Event) {
  const target = getTextInputControl(event.target);
  if (!target) {
    return;
  }
  pruneDisconnectedComposingTargets();
  composingTargets.delete(target);
  activeCompositionEndEvents += 1;
  queueMicrotask(() => {
    // 组件可能在 compositionend 的 nextTick 回调中写回 v-model，再延迟一层微任务退出。
    queueMicrotask(() => {
      activeCompositionEndEvents = Math.max(0, activeCompositionEndEvents - 1);
    });
  });
  for (const listener of [...compositionEndListeners]) {
    listener();
  }
}

function attachDocumentListeners() {
  if (typeof document === "undefined") {
    return;
  }
  document.addEventListener("input", handleInput, true);
  document.addEventListener("compositionstart", handleCompositionStart, true);
  document.addEventListener("compositionend", handleCompositionEnd, true);
  detachDocumentListeners = () => {
    document.removeEventListener("input", handleInput, true);
    document.removeEventListener("compositionstart", handleCompositionStart, true);
    document.removeEventListener("compositionend", handleCompositionEnd, true);
  };
}

export function trackTextInputEvents(): TextInputEventTracker {
  listenerRefCount += 1;
  if (!detachDocumentListeners) {
    attachDocumentListeners();
  }

  let released = false;
  const localListeners = new Set<() => void>();

  return {
    isTextInputEvent: () => activeTextInputEvents > 0,
    isComposing: () => isTextInputComposing(),
    isTextInputComposing,
    isCompositionEnding: () => activeCompositionEndEvents > 0,
    onCompositionEnd(listener) {
      const wrapped = () => listener();
      localListeners.add(wrapped);
      compositionEndListeners.add(wrapped);
      return () => {
        localListeners.delete(wrapped);
        compositionEndListeners.delete(wrapped);
      };
    },
    release() {
      if (released) {
        return;
      }
      released = true;
      for (const listener of localListeners) {
        compositionEndListeners.delete(listener);
      }
      localListeners.clear();
      listenerRefCount = Math.max(0, listenerRefCount - 1);
      if (listenerRefCount === 0) {
        detachDocumentListeners?.();
        detachDocumentListeners = undefined;
        activeTextInputEvents = 0;
        activeCompositionEndEvents = 0;
        activeInputTarget = null;
        composingTargets.clear();
      }
    },
  };
}
