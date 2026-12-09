import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";
import { AxiosError, type AxiosResponse } from "axios";
import { ElImageViewer } from "element-plus";
import type { UploadFile, UploadRequestOptions } from "element-plus";
import FileAPI, { type FileInfo } from "@/api/file-api";
import httpRequest from "@/utils/request";
import MultiImageUpload from "../Upload/MultiImageUpload.vue";

type UploadedImageFile = UploadFile & { path?: string };
type FileDeleteResult = Awaited<ReturnType<typeof FileAPI.delete>>;

const ElUploadStub = defineComponent({
  name: "ElUpload",
  props: {
    fileList: { type: Array, default: () => [] },
    beforeRemove: Function,
    httpRequest: Function,
    onSuccess: Function,
    onError: Function,
    onExceed: Function,
    beforeUpload: Function,
    limit: Number,
    accept: String,
    listType: String,
  },
  emits: ["update:fileList"],
  setup(props, { slots }) {
    return () =>
      h("div", { class: "el-upload-stub" }, [
        slots.default?.(),
        ...(props.fileList as UploadFile[]).map((file) =>
          h("div", { class: "upload-item-stub", "data-uid": String(file.uid) }, [
            slots.file?.({ file }),
          ])
        ),
      ]);
  },
});

const ElImageViewerStub = defineComponent({
  name: "ElImageViewer",
  props: {
    initialIndex: { type: Number, default: 0 },
    urlList: { type: Array, default: () => [] },
    zoomRate: { type: Number, default: 1 },
  },
  emits: ["close"],
  setup(props) {
    return () =>
      h("div", {
        class: "el-image-viewer-stub",
        "data-index": String(props.initialIndex),
        "data-urls": (props.urlList as string[]).join(","),
      });
  },
});

const messageMock = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
};

let revokeObjectURL: ReturnType<typeof vi.fn>;
let originalRevokeDescriptor: PropertyDescriptor | undefined;
let originalAdapter: typeof httpRequest.defaults.adapter;
let consoleError: ReturnType<typeof vi.spyOn>;

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function mountUpload(initial: string[] = [], { realViewer = false } = {}) {
  const Host = defineComponent({
    components: { MultiImageUpload },
    setup() {
      const value = ref<string[]>([...initial]);
      return { value };
    },
    template: `<MultiImageUpload v-model="value" :limit="2" />`,
  });
  const wrapper = mount(Host, {
    global: {
      stubs: {
        "el-upload": ElUploadStub,
        ...(realViewer ? {} : { "el-image-viewer": ElImageViewerStub }),
        AppIcon: true,
      },
      components: realViewer ? { ElImageViewer } : {},
    },
  });
  return {
    wrapper,
    getValue: () => (wrapper.vm as unknown as { value: string[] }).value,
  };
}

function uploadStub(wrapper: ReturnType<typeof mountUpload>["wrapper"]) {
  return wrapper.findComponent(ElUploadStub);
}

function uploadProps(wrapper: ReturnType<typeof mountUpload>["wrapper"]) {
  return uploadStub(wrapper).props() as {
    fileList: UploadedImageFile[];
    beforeRemove: (file: UploadFile, files: UploadFile[]) => boolean;
    httpRequest: (options: UploadRequestOptions) => Promise<unknown>;
    onSuccess: (info: FileInfo, file: UploadFile) => void;
    onError: (error: unknown, file: UploadFile) => void;
  };
}

async function setFiles(wrapper: ReturnType<typeof mountUpload>["wrapper"], files: UploadFile[]) {
  uploadStub(wrapper).vm.$emit("update:fileList", files);
  await nextTick();
}

async function appendFile(wrapper: ReturnType<typeof mountUpload>["wrapper"], file: UploadFile) {
  await setFiles(wrapper, [...uploadProps(wrapper).fileList, file]);
}

function makeUploadFile(uid: number, name: string, url = `blob:${name}`): UploadFile {
  return {
    uid,
    name,
    url,
    status: "uploading",
    percentage: 0,
    raw: {} as UploadFile["raw"],
  };
}

function rawFile(uid: number, name: string) {
  const file = new File(["image"], name, { type: "image/png" }) as File & { uid: number };
  file.uid = uid;
  return file;
}

function requestUpload(wrapper: ReturnType<typeof mountUpload>["wrapper"], file: UploadFile) {
  return uploadProps(wrapper).httpRequest({
    file: rawFile(file.uid, file.name),
  } as UploadRequestOptions);
}

function emitSuccess(
  wrapper: ReturnType<typeof mountUpload>["wrapper"],
  info: FileInfo,
  file: UploadFile
) {
  uploadProps(wrapper).onSuccess(info, file);
}

function emitError(
  wrapper: ReturnType<typeof mountUpload>["wrapper"],
  error: unknown,
  file: UploadFile
) {
  uploadProps(wrapper).onError(error, file);
}

async function clickRemove(wrapper: ReturnType<typeof mountUpload>["wrapper"], uid: number) {
  await wrapper
    .find(`.upload-item-stub[data-uid="${uid}"] .multi-image-upload__remove`)
    .trigger("click");
}

async function clickPreview(wrapper: ReturnType<typeof mountUpload>["wrapper"], uid: number) {
  await wrapper
    .find(`.upload-item-stub[data-uid="${uid}"] .multi-image-upload__preview`)
    .trigger("click");
}

function fileInfo(name: string, path = `files/1/${name}`): FileInfo {
  return { name, url: `https://cdn.example.com/${name}`, path };
}

function installFailingDeleteAdapter() {
  let calls = 0;
  httpRequest.defaults.adapter = async (config) => {
    calls += 1;
    const failedResponse: AxiosResponse = {
      data: { code: 50000, message: "删除失败" },
      status: 500,
      statusText: "Internal Server Error",
      headers: {},
      config,
    };
    throw new AxiosError("删除失败", "ERR_BAD_RESPONSE", config, undefined, failedResponse);
  };
  return { calls: () => calls };
}

async function completeUpload(
  wrapper: ReturnType<typeof mountUpload>["wrapper"],
  file: UploadFile,
  info: FileInfo
) {
  const promise = requestUpload(wrapper, file);
  await promise;
  emitSuccess(wrapper, info, file);
  await nextTick();
}

describe("MultiImageUpload", () => {
  beforeEach(() => {
    vi.spyOn(FileAPI, "upload");
    vi.spyOn(FileAPI, "delete");
    Object.values(messageMock).forEach((fn) => fn.mockReset());
    vi.stubGlobal("ElMessage", messageMock);

    consoleError = vi.spyOn(console, "error").mockImplementation(() => undefined);
    originalAdapter = httpRequest.defaults.adapter;

    revokeObjectURL = vi.fn();
    originalRevokeDescriptor = Object.getOwnPropertyDescriptor(URL, "revokeObjectURL");
    Object.defineProperty(URL, "revokeObjectURL", {
      configurable: true,
      writable: true,
      value: revokeObjectURL,
    });
  });

  afterEach(() => {
    httpRequest.defaults.adapter = originalAdapter;
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    if (originalRevokeDescriptor) {
      Object.defineProperty(URL, "revokeObjectURL", originalRevokeDescriptor);
    } else {
      Reflect.deleteProperty(URL, "revokeObjectURL");
    }
  });

  it("projects concurrent uploads in fileList order when B finishes before A", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(101, "a.png");
    const fileB = makeUploadFile(102, "b.png");
    const infoA = fileInfo("a.png");
    const infoB = fileInfo("b.png");
    const deferredA = deferred<FileInfo>();
    const deferredB = deferred<FileInfo>();
    vi.mocked(FileAPI.upload)
      .mockReturnValueOnce(deferredA.promise)
      .mockReturnValueOnce(deferredB.promise);

    await setFiles(wrapper, [fileA]);
    const requestA = requestUpload(wrapper, fileA);
    await appendFile(wrapper, fileB);
    const requestB = requestUpload(wrapper, fileB);

    deferredB.resolve(infoB);
    await requestB;
    emitSuccess(wrapper, infoB, fileB);
    await nextTick();
    expect(getValue()).toEqual([infoB.url]);
    expect(FileAPI.upload).toHaveBeenCalledWith(expect.any(FormData), undefined, {
      skipErrorMessage: true,
    });

    deferredA.resolve(infoA);
    await requestA;
    emitSuccess(wrapper, infoA, fileA);
    await nextTick();
    expect(getValue()).toEqual([infoA.url, infoB.url]);
  });

  it("deletes a completed image by path while another upload is in flight", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(111, "a.png");
    const fileB = makeUploadFile(112, "b.png");
    const infoA = fileInfo("a.png");
    const infoB = fileInfo("b.png");
    const deferredA = deferred<FileInfo>();
    const deferredB = deferred<FileInfo>();
    vi.mocked(FileAPI.upload)
      .mockReturnValueOnce(deferredA.promise)
      .mockReturnValueOnce(deferredB.promise);
    vi.mocked(FileAPI.delete).mockResolvedValue(true as never);

    await setFiles(wrapper, [fileA]);
    const requestA = requestUpload(wrapper, fileA);
    await appendFile(wrapper, fileB);
    const requestB = requestUpload(wrapper, fileB);

    deferredB.resolve(infoB);
    await requestB;
    emitSuccess(wrapper, infoB, fileB);
    await nextTick();
    expect(getValue()).toEqual([infoB.url]);

    await clickRemove(wrapper, fileB.uid);
    await flushPromises();
    expect(FileAPI.delete).toHaveBeenCalledWith(infoB.path, { skipErrorMessage: true });
    expect(getValue()).toEqual([]);

    deferredA.resolve(infoA);
    await requestA;
    emitSuccess(wrapper, infoA, fileA);
    await nextTick();
    expect(getValue()).toEqual([infoA.url]);
  });

  it("cleans up a cancelled upload once after late success and reports cleanup failures", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(121, "a.png");
    const infoA = fileInfo("a.png");
    const deferredA = deferred<FileInfo>();
    vi.mocked(FileAPI.upload).mockReturnValue(deferredA.promise);
    vi.mocked(FileAPI.delete).mockRejectedValue(new Error("cleanup failed"));

    await setFiles(wrapper, [fileA]);
    const requestA = requestUpload(wrapper, fileA);
    await clickRemove(wrapper, fileA.uid);
    expect(revokeObjectURL).toHaveBeenCalledWith(fileA.url);

    deferredA.resolve(infoA);
    await requestA;
    await flushPromises();

    expect(FileAPI.delete).toHaveBeenCalledTimes(1);
    expect(FileAPI.delete).toHaveBeenCalledWith(infoA.path, { skipErrorMessage: true });
    expect(getValue()).toEqual([]);
    expect(messageMock.success).not.toHaveBeenCalled();
    expect(messageMock.error).toHaveBeenCalledWith(expect.stringContaining("cleanup failed"));
  });

  it("does not revive or misreport a cancelled upload after late failure", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(131, "a.png");
    const deferredA = deferred<FileInfo>();
    vi.mocked(FileAPI.upload).mockReturnValue(deferredA.promise);

    await setFiles(wrapper, [fileA]);
    const requestA = requestUpload(wrapper, fileA);
    await clickRemove(wrapper, fileA.uid);

    deferredA.reject(new Error("late failure"));
    await expect(requestA).rejects.toThrow("late failure");
    await flushPromises();

    expect(getValue()).toEqual([]);
    expect(messageMock.error).not.toHaveBeenCalled();
    expect(messageMock.success).not.toHaveBeenCalled();
    expect(FileAPI.delete).not.toHaveBeenCalled();
  });

  it("keeps a completed image when deletion fails, deduplicates clicks and retries", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(141, "a.png");
    const infoA = fileInfo("a.png");
    vi.mocked(FileAPI.upload).mockResolvedValue(infoA);
    const deleteDeferred = deferred<FileDeleteResult>();
    vi.mocked(FileAPI.delete).mockReturnValueOnce(deleteDeferred.promise);

    await setFiles(wrapper, [fileA]);
    await completeUpload(wrapper, fileA, infoA);
    expect(getValue()).toEqual([infoA.url]);

    await clickRemove(wrapper, fileA.uid);
    await clickRemove(wrapper, fileA.uid);
    expect(FileAPI.delete).toHaveBeenCalledTimes(1);

    deleteDeferred.reject(new Error("network error"));
    await flushPromises();
    expect(messageMock.error).toHaveBeenCalledWith(expect.stringContaining("network error"));
    expect(getValue()).toEqual([infoA.url]);

    vi.mocked(FileAPI.delete).mockResolvedValueOnce(true as never);
    await clickRemove(wrapper, fileA.uid);
    await flushPromises();
    expect(FileAPI.delete).toHaveBeenCalledTimes(2);
    expect(getValue()).toEqual([]);
  });

  it("previews and keeps historical URL-only images without a delete path", async () => {
    const historyUrl = "https://cdn.example.com/history.png";
    const { wrapper, getValue } = mountUpload([historyUrl]);
    await nextTick();
    const [historyFile] = uploadProps(wrapper).fileList;

    await clickPreview(wrapper, historyFile.uid);
    const viewer = wrapper.findComponent(ElImageViewerStub);
    expect(viewer.props("initialIndex")).toBe(0);
    expect(viewer.props("urlList")).toEqual([historyUrl]);

    await clickRemove(wrapper, historyFile.uid);
    await flushPromises();
    expect(messageMock.warning).toHaveBeenCalledWith("缺少文件路径，无法删除");
    expect(FileAPI.delete).not.toHaveBeenCalled();
    expect(getValue()).toEqual([historyUrl]);
    expect(uploadProps(wrapper).fileList).toHaveLength(1);
  });

  it("routes before-remove through the same uid deletion and returns false", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(151, "a.png");
    const infoA = fileInfo("a.png");
    vi.mocked(FileAPI.upload).mockResolvedValue(infoA);
    vi.mocked(FileAPI.delete).mockResolvedValue(true as never);

    await setFiles(wrapper, [fileA]);
    await completeUpload(wrapper, fileA, infoA);
    const uploadFile = uploadProps(wrapper).fileList[0];

    const result = uploadProps(wrapper).beforeRemove(uploadFile, [uploadFile]);
    expect(result).toBe(false);
    await flushPromises();

    expect(FileAPI.delete).toHaveBeenCalledWith(infoA.path, { skipErrorMessage: true });
    expect(getValue()).toEqual([]);
  });

  it("closes the viewer when the previewed image is deleted and ignores in-flight previews", async () => {
    const { wrapper, getValue } = mountUpload();
    const fileA = makeUploadFile(161, "a.png");
    const fileB = makeUploadFile(162, "b.png");
    const fileC = makeUploadFile(163, "c.png");
    const infoA = fileInfo("a.png");
    const infoB = fileInfo("b.png");
    vi.mocked(FileAPI.upload).mockResolvedValueOnce(infoA).mockResolvedValueOnce(infoB);
    vi.mocked(FileAPI.delete).mockResolvedValue(true as never);

    await setFiles(wrapper, [fileA]);
    await completeUpload(wrapper, fileA, infoA);
    await appendFile(wrapper, fileB);
    await completeUpload(wrapper, fileB, infoB);
    expect(getValue()).toEqual([infoA.url, infoB.url]);

    await clickPreview(wrapper, fileB.uid);
    expect(wrapper.findComponent(ElImageViewerStub).props("initialIndex")).toBe(1);

    await clickRemove(wrapper, fileB.uid);
    await flushPromises();
    expect(wrapper.findComponent(ElImageViewerStub).exists()).toBe(false);

    await clickPreview(wrapper, fileA.uid);
    expect(wrapper.findComponent(ElImageViewerStub).props("initialIndex")).toBe(0);
    await clickRemove(wrapper, fileA.uid);
    await flushPromises();
    expect(wrapper.findComponent(ElImageViewerStub).exists()).toBe(false);
    expect(getValue()).toEqual([]);

    await appendFile(wrapper, fileC);
    await clickPreview(wrapper, fileC.uid);
    expect(wrapper.findComponent(ElImageViewerStub).exists()).toBe(false);
  });

  it("revokes blob URLs for success, failure and unmount while cleaning late uploads", async () => {
    const { wrapper: successWrapper } = mountUpload();
    const successFile = makeUploadFile(171, "success.png");
    const successBlobUrl = successFile.url;
    const successInfo = fileInfo("success.png");
    vi.mocked(FileAPI.upload).mockResolvedValue(successInfo);
    await setFiles(successWrapper, [successFile]);
    await completeUpload(successWrapper, successFile, successInfo);
    expect(revokeObjectURL).toHaveBeenCalledWith(successBlobUrl);
    successWrapper.unmount();

    const { wrapper: failureWrapper } = mountUpload();
    const failureFile = makeUploadFile(172, "failure.png");
    const failureDeferred = deferred<FileInfo>();
    vi.mocked(FileAPI.upload).mockReturnValue(failureDeferred.promise);
    await setFiles(failureWrapper, [failureFile]);
    const failureRequest = requestUpload(failureWrapper, failureFile);
    failureDeferred.reject(new Error("upload failed"));
    await expect(failureRequest).rejects.toThrow("upload failed");
    emitError(failureWrapper, new Error("upload failed"), failureFile);
    await nextTick();
    expect(revokeObjectURL).toHaveBeenCalledWith(failureFile.url);
    expect(messageMock.error).toHaveBeenCalledTimes(1);
    expect(messageMock.error).toHaveBeenCalledWith("上传失败: upload failed");
    failureWrapper.unmount();

    revokeObjectURL.mockClear();
    messageMock.error.mockClear();
    const { wrapper: unmountWrapper } = mountUpload();
    const lateFile = makeUploadFile(173, "late.png");
    const lateInfo = fileInfo("late.png");
    const lateDeferred = deferred<FileInfo>();
    vi.mocked(FileAPI.upload).mockReturnValue(lateDeferred.promise);
    vi.mocked(FileAPI.delete).mockResolvedValue(true as never);
    await setFiles(unmountWrapper, [lateFile]);
    const lateOnSuccess = uploadProps(unmountWrapper).onSuccess;
    const lateRequest = requestUpload(unmountWrapper, lateFile);
    unmountWrapper.unmount();
    expect(revokeObjectURL).toHaveBeenCalledWith(lateFile.url);

    lateDeferred.resolve(lateInfo);
    await lateRequest;
    await flushPromises();
    lateOnSuccess(lateInfo, lateFile);
    await flushPromises();

    expect(FileAPI.delete).toHaveBeenCalledTimes(1);
    expect(FileAPI.delete).toHaveBeenCalledWith(lateInfo.path, { skipErrorMessage: true });
    expect(messageMock.error).not.toHaveBeenCalled();
  });

  it("keeps the previewed image stable when earlier uploads complete", async () => {
    const { wrapper, getValue } = mountUpload([], { realViewer: true });
    const fileA = makeUploadFile(181, "a.png");
    const fileB = makeUploadFile(182, "b.png");
    const fileC = makeUploadFile(183, "c.png");
    const infoA = fileInfo("a.png");
    const infoB = fileInfo("b.png");
    const infoC = fileInfo("c.png");
    const deferredA = deferred<FileInfo>();
    const deferredB = deferred<FileInfo>();
    vi.mocked(FileAPI.upload)
      .mockReturnValueOnce(deferredA.promise)
      .mockReturnValueOnce(deferredB.promise)
      .mockResolvedValueOnce(infoC);
    vi.mocked(FileAPI.delete).mockResolvedValue(true as never);

    await setFiles(wrapper, [fileA]);
    const requestA = requestUpload(wrapper, fileA);
    await appendFile(wrapper, fileB);
    const requestB = requestUpload(wrapper, fileB);

    deferredB.resolve(infoB);
    await requestB;
    emitSuccess(wrapper, infoB, fileB);
    await flushPromises();

    await clickPreview(wrapper, fileB.uid);
    await flushPromises();
    const viewer = wrapper.findComponent(ElImageViewer);
    expect(viewer.exists()).toBe(true);
    const currentViewerImage = () => wrapper.find(".el-image-viewer__img").attributes("src");
    expect(currentViewerImage()).toBe(infoB.url);

    deferredA.resolve(infoA);
    await requestA;
    emitSuccess(wrapper, infoA, fileA);
    await flushPromises();
    expect(getValue()).toEqual([infoA.url, infoB.url]);
    expect(currentViewerImage()).toBe(infoB.url);

    await wrapper.find(".el-image-viewer__prev").trigger("click");
    await flushPromises();
    expect(currentViewerImage()).toBe(infoA.url);

    await appendFile(wrapper, fileC);
    await completeUpload(wrapper, fileC, infoC);
    await flushPromises();
    expect(getValue()).toEqual([infoA.url, infoB.url, infoC.url]);
    expect(currentViewerImage()).toBe(infoA.url);

    await clickRemove(wrapper, fileB.uid);
    await flushPromises();
    expect(getValue()).toEqual([infoA.url, infoC.url]);
    expect(currentViewerImage()).toBe(infoA.url);

    await clickRemove(wrapper, fileA.uid);
    await flushPromises();
    expect(wrapper.findComponent(ElImageViewer).exists()).toBe(false);
    wrapper.unmount();
  });

  it("suppresses the global message when unmounted orphan cleanup delete fails", async () => {
    vi.mocked(FileAPI.delete).mockRestore();
    const adapter = installFailingDeleteAdapter();
    const { wrapper } = mountUpload();
    const lateFile = makeUploadFile(191, "orphan.png");
    const lateInfo = fileInfo("orphan.png");
    const lateDeferred = deferred<FileInfo>();
    vi.mocked(FileAPI.upload).mockReturnValue(lateDeferred.promise);

    await setFiles(wrapper, [lateFile]);
    const lateRequest = requestUpload(wrapper, lateFile);
    wrapper.unmount();
    lateDeferred.resolve(lateInfo);
    await lateRequest;
    await flushPromises();

    expect(adapter.calls()).toBe(1);
    expect(messageMock.error).not.toHaveBeenCalled();
    expect(consoleError).toHaveBeenCalled();
  });

  it("shows one message when mounted cancelled cleanup delete fails", async () => {
    vi.mocked(FileAPI.delete).mockRestore();
    const adapter = installFailingDeleteAdapter();
    const { wrapper } = mountUpload();
    const file = makeUploadFile(192, "cancelled.png");
    const info = fileInfo("cancelled.png");
    const uploadDeferred = deferred<FileInfo>();
    vi.mocked(FileAPI.upload).mockReturnValue(uploadDeferred.promise);

    await setFiles(wrapper, [file]);
    const request = requestUpload(wrapper, file);
    await clickRemove(wrapper, file.uid);
    uploadDeferred.resolve(info);
    await request;
    await flushPromises();

    expect(adapter.calls()).toBe(1);
    expect(messageMock.error).toHaveBeenCalledTimes(1);
    expect(messageMock.error).toHaveBeenCalledWith(expect.stringContaining("清理已取消上传失败"));
    expect(consoleError).toHaveBeenCalled();
  });

  it("shows one message when a mounted delete fails through the interceptor", async () => {
    const { wrapper } = mountUpload();
    const file = makeUploadFile(193, "delete.png");
    const info = fileInfo("delete.png");
    vi.mocked(FileAPI.upload).mockResolvedValue(info);
    await setFiles(wrapper, [file]);
    await completeUpload(wrapper, file, info);

    vi.mocked(FileAPI.delete).mockRestore();
    const adapter = installFailingDeleteAdapter();
    await clickRemove(wrapper, file.uid);
    await flushPromises();

    expect(adapter.calls()).toBe(1);
    expect(messageMock.error).toHaveBeenCalledTimes(1);
    expect(messageMock.error).toHaveBeenCalledWith(expect.stringContaining("删除失败"));
    expect(consoleError).toHaveBeenCalled();
  });
});
