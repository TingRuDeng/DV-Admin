import { expect, test, type Page, type Route } from "@playwright/test";

interface MockState {
  uploadCount: number;
  deletedPaths: string[];
}

interface AuthMockOptions {
  username?: string;
  name?: string;
  roles?: string[];
  perms?: string[];
}

interface MockRouteContext {
  route: Route;
  method: string;
  path: string;
  searchParams: URLSearchParams;
  state: MockState;
  auth: AuthMockOptions;
}

const API_PREFIX = "/dev-api";
const FILES_PATH = "/api/v1/files/";
const DEFAULT_FILE_PERMS = ["demo:upload:query"];
const UPLOADED_FILE = {
  name: "e2e-file.txt",
  url: "http://127.0.0.1/media/files/1/e2e-file.txt",
  path: "files/1/e2e-file.txt",
};
const MULTI_IMAGE_FILE = {
  name: "e2e-multi.png",
  url: "http://127.0.0.1/media/files/1/e2e-multi.png",
  path: "files/1/e2e-multi.png",
};
const ONE_PIXEL_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9Zl1sAAAAASUVORK5CYII=",
  "base64"
);
const MULTI_IMAGE_HISTORY_URL = "https://s2.loli.net/2023/05/24/yNsxFC8rLHMZQcK.jpg";

function createMockState(): MockState {
  return {
    uploadCount: 0,
    deletedPaths: [],
  };
}

async function fulfillJson(route: Route, data: unknown, status = 200) {
  await route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(data),
  });
}

function success(data: unknown) {
  return { code: 20000, message: "成功", data };
}

async function installFileUploadMocks(page: Page, state: MockState, auth: AuthMockOptions = {}) {
  await page.route(`**${API_PREFIX}/api/v1/**`, async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const context = {
      route,
      method: request.method(),
      path: url.pathname.replace(API_PREFIX, ""),
      searchParams: url.searchParams,
      state,
      auth,
    };

    if (await handleAuthRequest(context)) return;
    if (await handleFileRequest(context)) return;

    await fulfillJson(
      route,
      { code: 404, message: `未 mock 的接口: ${context.method} ${context.path}`, data: null },
      404
    );
  });
}

async function handleAuthRequest(context: MockRouteContext) {
  if (context.method === "POST" && context.path === "/api/v1/oauth/login/") {
    await fulfillJson(
      context.route,
      success({
        accessToken: "test-access-token",
        refreshToken: "test-refresh-token",
        tokenType: "bearer",
        expiresIn: 3600,
      })
    );
    return true;
  }

  if (context.method === "GET" && context.path === "/api/v1/oauth/info/") {
    await fulfillJson(context.route, success(createAuthInfo(context.auth)));
    return true;
  }

  if (context.method === "GET" && context.path === "/api/v1/oauth/menus/routes/") {
    await fulfillJson(context.route, success(buildRoutes()));
    return true;
  }

  return false;
}

function createAuthInfo(auth: AuthMockOptions) {
  return {
    id: "1",
    username: auth.username ?? "admin",
    name: auth.name ?? "管理员",
    roles: auth.roles ?? ["admin"],
    perms: auth.perms ?? DEFAULT_FILE_PERMS,
  };
}

async function handleFileRequest(context: MockRouteContext) {
  if (context.method === "POST" && context.path === FILES_PATH) {
    context.state.uploadCount += 1;
    const requestBody = context.route.request().postDataBuffer()?.toString("utf8") ?? "";
    const uploadedFile = requestBody.includes(MULTI_IMAGE_FILE.name)
      ? MULTI_IMAGE_FILE
      : UPLOADED_FILE;
    await fulfillJson(context.route, success(uploadedFile));
    return true;
  }

  if (context.method === "DELETE" && context.path === FILES_PATH) {
    context.state.deletedPaths.push(context.searchParams.get("filePath") ?? "");
    await fulfillJson(context.route, success(null));
    return true;
  }

  return false;
}

function buildRoutes() {
  return [
    {
      path: "/demo",
      component: "Layout",
      name: "Demo",
      meta: { title: "组件示例", icon: "component" },
      children: [
        {
          path: "upload",
          component: "demo/upload",
          name: "DemoUpload",
          meta: { title: "文件上传", perms: DEFAULT_FILE_PERMS },
        },
      ],
    },
  ];
}

test.describe("文件上传删除链路 smoke", () => {
  test("上传后使用后端返回的相对 path 删除文件", async ({ page }) => {
    const state = createMockState();
    await installFileUploadMocks(page, state);

    await page.goto("/login?redirect=%2Fdemo%2Fupload");
    await page.getByLabel("用户名").fill("admin");
    await page.getByLabel("密码").fill("123456");
    await page.getByRole("button", { name: /登\s*录|Login/i }).click();

    await expect(page).toHaveURL(/\/demo\/upload/);
    const fileUploadFormItem = page.locator(".el-form-item", { hasText: "文件上传" });
    await expect(fileUploadFormItem.getByRole("button", { name: "上传文件" })).toBeVisible();

    await fileUploadFormItem.locator("input[type=file]").setInputFiles({
      name: UPLOADED_FILE.name,
      mimeType: "text/plain",
      buffer: Buffer.from("file upload delete e2e"),
    });

    await expect.poll(() => state.uploadCount).toBe(1);
    const uploadedRow = fileUploadFormItem
      .locator(".el-upload-list__item")
      .filter({ hasText: UPLOADED_FILE.name });
    await expect(uploadedRow).toBeVisible();

    await uploadedRow.hover();
    await uploadedRow.locator(".el-icon--close").click();

    await expect.poll(() => state.deletedPaths).toEqual([UPLOADED_FILE.path]);
    await expect(fileUploadFormItem.getByText(UPLOADED_FILE.name)).toHaveCount(0);
  });

  test("多图上传删除使用 uid 维护的相对 path，历史无 path 图保留", async ({ page }) => {
    const state = createMockState();
    await installFileUploadMocks(page, state);

    await page.goto("/login?redirect=%2Fdemo%2Fupload");
    await page.getByLabel("用户名").fill("admin");
    await page.getByLabel("密码").fill("123456");
    await page.getByRole("button", { name: /登\s*录|Login/i }).click();

    await expect(page).toHaveURL(/\/demo\/upload/);
    const multiImageFormItem = page.locator(".el-form-item", { hasText: "多图上传" });
    const imageItems = multiImageFormItem.locator(".el-upload-list__item");
    await expect(imageItems).toHaveCount(1);
    await expect(multiImageFormItem.locator(`img[src="${MULTI_IMAGE_HISTORY_URL}"]`)).toBeVisible();

    await imageItems.first().hover();
    await imageItems.first().locator(".multi-image-upload__remove").click();
    await expect(page.getByText("缺少文件路径，无法删除")).toBeVisible();
    expect(state.deletedPaths).toEqual([]);
    await expect(imageItems).toHaveCount(1);

    await multiImageFormItem.locator("input[type=file]").setInputFiles({
      name: MULTI_IMAGE_FILE.name,
      mimeType: "image/png",
      buffer: ONE_PIXEL_PNG,
    });

    await expect.poll(() => state.uploadCount).toBe(1);
    await expect(imageItems).toHaveCount(2);
    const uploadedItem = imageItems.filter({
      has: page.locator('img[src*="e2e-multi.png"]'),
    });
    await expect(uploadedItem).toBeVisible();

    await uploadedItem.hover();
    await uploadedItem.locator(".multi-image-upload__remove").click();

    await expect.poll(() => state.deletedPaths).toEqual([MULTI_IMAGE_FILE.path]);
    await expect(imageItems).toHaveCount(1);
    await expect(multiImageFormItem.locator(`img[src="${MULTI_IMAGE_HISTORY_URL}"]`)).toBeVisible();
  });
});
