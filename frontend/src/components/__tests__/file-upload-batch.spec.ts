import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";
import type { UploadFile, UploadRequestOptions } from "element-plus";
import FileAPI from "@/api/file-api";

const mocks = vi.hoisted(() => ({
  upload: vi.fn(),
  delete: vi.fn(),
  download: vi.fn(),
}));

vi.mock("@/api/file-api", () => ({
  default: {
    upload: mocks.upload,
    delete: mocks.delete,
    download: mocks.download,
  },
}));

import FileUpload from "../Upload/FileUpload.vue";

const ElUploadStub = defineComponent({
  name: "ElUpload",
  props: {
    fileList: { type: Array, default: () => [] },
    beforeUpload: Function,
    httpRequest: Function,
    onSuccess: Function,
    onError: Function,
    accept: String,
    limit: Number,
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

const messageMock = {
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
};

function mountUpload() {
  const Host = defineComponent({
    components: { FileUpload },
    setup() {
      const value = ref<Array<{ name?: string; url?: string; path?: string }>>([]);
      return { value };
    },
    template: `<FileUpload v-model="value" :limit="5" />`,
  });
  const wrapper = mount(Host, {
    global: {
      stubs: { "el-upload": ElUploadStub, "el-button": true, AppIcon: true },
    },
  });
  return {
    wrapper,
    getValue: () => (wrapper.vm as unknown as { value: Array<Record<string, string>> }).value,
  };
}

describe("FileUpload batch finalization", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    Object.values(messageMock).forEach((fn) => fn.mockReset());
    vi.stubGlobal("ElMessage", messageMock);
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mocks.upload.mockResolvedValue({ name: "a.txt", url: "/media/a.txt", path: "/media/a.txt" });
    mocks.delete.mockResolvedValue(undefined);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("finalizes mixed success/failure batch only once it is complete", async () => {
    const { wrapper, getValue } = mountUpload();
    const upload = wrapper.findComponent(ElUploadStub);
    const successFile = {
      uid: 1,
      name: "a.txt",
      url: "",
      status: "success",
      response: { name: "a.txt", url: "/media/a.txt", path: "/media/a.txt" },
    } as UploadFile;
    const failedFile = {
      uid: 2,
      name: "b.txt",
      url: "",
      status: "fail",
    } as UploadFile;
    upload.vm.$emit("update:fileList", [
      { ...successFile, status: "uploading" },
      { ...failedFile, status: "uploading" },
    ]);
    await nextTick();

    const props = upload.props() as {
      onSuccess: (response: unknown, file: UploadFile, files: UploadFile[]) => void;
      onError: (error: unknown, file: UploadFile, files: UploadFile[]) => void;
      httpRequest: (options: UploadRequestOptions) => Promise<unknown>;
    };

    props.onSuccess(successFile.response, successFile, [
      { ...successFile, status: "uploading" },
      { ...failedFile, status: "uploading" },
    ]);
    await nextTick();
    expect(getValue()).toEqual([]);

    props.onError(new Error("upload failed"), failedFile, [successFile, failedFile]);
    await flushPromises();

    expect(getValue()).toEqual([{ name: "a.txt", url: "/media/a.txt", path: "/media/a.txt" }]);
    expect(upload.find(".upload-item-stub[data-uid='2']").exists()).toBe(false);
    expect(messageMock.success).toHaveBeenCalledWith("上传成功");
    expect(messageMock.error).toHaveBeenCalledWith("上传失败");

    await props.httpRequest({ file: { uid: 3, name: "c.txt" } } as UploadRequestOptions);
    expect(FileAPI.upload).toHaveBeenCalledWith(expect.any(FormData), expect.any(Function), {
      skipErrorMessage: true,
    });
  });
});
