import { expect, test, type Response } from "@playwright/test";

const username = process.env.REAL_BACKEND_USERNAME || "admin";
const password = process.env.REAL_BACKEND_PASSWORD || "123456";
const apiBasePath = "/dev-api/api/v1";

interface Envelope<T = unknown> {
  code?: number;
  message?: string;
  data?: T;
}

interface RouteNode {
  path?: unknown;
  component?: unknown;
  name?: unknown;
  redirect?: unknown;
  meta?: Record<string, unknown>;
  children?: RouteNode[];
}

interface UserInfoPayload {
  username?: string;
  roles?: string[];
  perms?: string[];
}

interface TokenPayload {
  accessToken: string;
  refreshToken: string;
  tokenType: string;
  expiresIn: number;
  refreshExpiresIn: number;
}

test.describe("Go Phase 1 认证闭环", () => {
  test("登录、动态路由、登出与令牌撤销", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(error.message));
    await page.addInitScript(() => {
      localStorage.setItem("vea:ui:layout", "left");
    });

    await page.goto("/login");
    await page.getByLabel("用户名").fill(username);
    await page.getByLabel("密码").fill(password);

    const loginPromise = waitForApiResponse(page, "/api/v1/oauth/login/", "POST");
    const infoPromise = waitForApiResponse(page, "/api/v1/oauth/info/", "GET");
    const routesPromise = waitForApiResponse(page, "/api/v1/oauth/menus/routes/", "GET");
    await page.getByRole("button", { name: /登\s*录|Login/i }).click();
    const [loginResponse, infoResponse, routesResponse] = await Promise.all([
      loginPromise,
      infoPromise,
      routesPromise,
    ]);

    await expect(page).toHaveURL(/\/dashboard$/);

    const loginPayload = await readEnvelope<TokenPayload>(loginResponse, 20000);
    expect(loginPayload).toMatchObject({
      tokenType: "bearer",
    });
    expect(loginPayload.accessToken).not.toBe("");
    expect(loginPayload.refreshToken).not.toBe("");
    expect(loginPayload.expiresIn).toBeGreaterThan(0);
    expect(loginPayload.refreshExpiresIn).toBeGreaterThan(0);

    const infoPayload = await readEnvelope<UserInfoPayload>(infoResponse, 20000);
    expect(infoPayload.username).toBe(username);
    expect(Array.isArray(infoPayload.roles)).toBe(true);
    expect(infoPayload.roles).toContain("ROOT");
    expect(Array.isArray(infoPayload.perms)).toBe(true);

    const routesPayload = await readEnvelope<RouteNode[]>(routesResponse, 20000);
    expect(Array.isArray(routesPayload)).toBe(true);
    expect(routesPayload.length).toBeGreaterThan(0);
    routesPayload.forEach(assertRouteTree);
    const systemRoute = routesPayload.find((route) => route.path === "/system");
    expect(systemRoute).toBeDefined();
    expect(systemRoute?.component).toBe("Layout");
    expect(systemRoute?.children?.some((child) => child.component === "system/user/index")).toBe(
      true
    );

    const sidebar = page.locator(".layout__sidebar");
    await expect(sidebar).toContainText("系统管理");
    await expect(sidebar).toContainText("用户管理");

    const oldAccessToken = loginPayload.accessToken;
    const oldRefreshToken = loginPayload.refreshToken;

    const logoutPromise = waitForApiResponse(page, "/api/v1/oauth/logout/", "POST");
    await page.getByRole("button", { name: /用户菜单|User menu/i }).click();
    await page.getByRole("menuitem", { name: /退出登录|Logout/i }).click();
    await page.getByRole("button", { name: "确定", exact: true }).click();
    const logoutResponse = await logoutPromise;
    const logoutPayload = await readEnvelope<null>(logoutResponse, 20000);
    expect(logoutPayload).toBeNull();
    await expect(page).toHaveURL(/\/login/);

    const revokedInfoResponse = await page.request.get(`${apiBasePath}/oauth/info/`, {
      headers: { Authorization: `Bearer ${oldAccessToken}` },
    });
    expect(revokedInfoResponse.status()).toBe(401);
    const revokedInfoPayload = (await revokedInfoResponse.json()) as Envelope;
    expect(revokedInfoPayload.code).toBe(40001);
    expect(revokedInfoPayload.data).toBeNull();

    const revokedRefreshResponse = await page.request.post(`${apiBasePath}/oauth/refresh-token/`, {
      data: { refreshToken: oldRefreshToken },
    });
    expect(revokedRefreshResponse.status()).toBe(401);
    const revokedRefreshPayload = (await revokedRefreshResponse.json()) as Envelope;
    expect(revokedRefreshPayload.code).toBe(40002);
    expect(revokedRefreshPayload.data).toBeNull();

    expect(pageErrors).toEqual([]);
  });
});

function waitForApiResponse(
  page: import("@playwright/test").Page,
  path: string,
  method: string
): Promise<Response> {
  return page.waitForResponse(
    (response) =>
      response.url().includes(path) &&
      response.request().method() === method &&
      response.status() === 200
  );
}

async function readEnvelope<T>(response: Response, expectedCode: number): Promise<T> {
  expect(response.status()).toBe(200);
  const payload = (await response.json()) as Envelope<T>;
  expect(payload.code).toBe(expectedCode);
  return payload.data as T;
}

function assertRouteTree(route: RouteNode) {
  expect(typeof route.path).toBe("string");
  expect(typeof route.component).toBe("string");
  expect(route.component).not.toBe("");
  expect(typeof route.name).toBe("string");
  expect(route.meta).toBeTruthy();
  const meta = route.meta ?? {};
  expect(typeof meta.title).toBe("string");
  expect(typeof meta.icon).toBe("string");
  expect(typeof meta.hidden).toBe("boolean");
  expect(typeof meta.alwaysShow).toBe("boolean");
  expect(typeof meta.keepAlive).toBe("boolean");
  expect(Array.isArray(meta.params)).toBe(true);
  if ("children" in route) {
    expect(Array.isArray(route.children)).toBe(true);
    expect(route.children?.length).toBeGreaterThan(0);
    route.children?.forEach(assertRouteTree);
  }
}
