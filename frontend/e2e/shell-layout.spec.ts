import { expect, test, type Locator, type Page, type Route } from "@playwright/test";

const API_PREFIX = "/dev-api";
const USER_PERMS = ["system:users:query"];

function success(data: unknown) {
  return { code: 20000, message: "成功", data };
}

async function fulfillJson(route: Route, data: unknown, status = 200) {
  await route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(data),
  });
}

const EMPTY_SVG_AVATAR =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='32' height='32'/%3E";

async function installShellMocks(page: Page, { avatar = EMPTY_SVG_AVATAR } = {}) {
  await page.route(`**${API_PREFIX}/api/v1/**`, async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace(API_PREFIX, "");
    const method = request.method();

    if (method === "POST" && path === "/api/v1/oauth/login/") {
      await fulfillJson(
        route,
        success({
          accessToken: "shell-access-token",
          refreshToken: "shell-refresh-token",
          tokenType: "bearer",
          expiresIn: 3600,
        })
      );
      return;
    }

    if (method === "GET" && path === "/api/v1/oauth/info/") {
      await fulfillJson(
        route,
        success({
          id: "1",
          username: "admin",
          name: "管理员",
          avatar,
          roles: ["admin"],
          perms: USER_PERMS,
        })
      );
      return;
    }

    if (method === "GET" && path === "/api/v1/oauth/menus/routes/") {
      await fulfillJson(
        route,
        success([
          {
            path: "/system",
            component: "Layout",
            name: "System",
            meta: { title: "系统管理", icon: "settings" },
            children: [
              {
                path: "users",
                component: "system/user/index",
                name: "User",
                meta: {
                  title: "用户管理",
                  icon: "user",
                  perms: USER_PERMS,
                  keepAlive: true,
                  cacheKey: "User",
                },
              },
              {
                path: "roles",
                component: "system/role/index",
                name: "Role",
                meta: {
                  title: "角色管理",
                  icon: "role",
                },
              },
            ],
          },
        ])
      );
      return;
    }

    if (method === "GET" && path === "/api/v1/system/users/") {
      await fulfillJson(
        route,
        success({
          list: [
            {
              id: "101",
              username: "admin_mock",
              name: "管理员",
              deptName: "研发部",
              mobile: "13800138000",
              email: "admin@example.com",
              isActive: 1,
              roleNames: "管理员",
            },
          ],
          total: 1,
        })
      );
      return;
    }

    if (method === "GET" && path === "/api/v1/system/departments/") {
      await fulfillJson(route, success([{ id: 1, label: "研发部", name: "研发部", children: [] }]));
      return;
    }

    if (method === "GET" && path === "/api/v1/system/roles/options/") {
      await fulfillJson(route, success([{ id: 1, label: "管理员", value: 1 }]));
      return;
    }

    if (method === "GET" && path === "/api/v1/system/notices/my-page/") {
      await fulfillJson(route, success({ list: [], total: 0 }));
      return;
    }

    await fulfillJson(
      route,
      { code: 404, message: `未 mock 的接口: ${method} ${path}`, data: null },
      404
    );
  });
}

async function setPreferences(page: Page, preferences: Record<string, string>) {
  await page.addInitScript((values) => {
    Object.entries(values).forEach(([key, value]) => {
      if (localStorage.getItem(key) === null) {
        localStorage.setItem(key, value);
      }
    });
  }, preferences);
}

async function login(page: Page) {
  await page.goto("/login?redirect=%2Fsystem%2Fusers");
  await page.getByLabel("用户名").fill("admin");
  await page.getByLabel("密码").fill("123456");
  await page.getByRole("button", { name: /登\s*录|Login/i }).click();

  await expect(page).toHaveURL(/\/system\/users/, { timeout: 20000 });
  await expect(page.locator(".ff-user-page .ff-table")).toBeVisible();
}

async function switchLayout(page: Page, layout: "left" | "top" | "mix" | "double") {
  await page.evaluate((value) => localStorage.setItem("vea:ui:layout", value), layout);
  await page.reload();
  await expect(page.locator(`.layout-${layout}`)).toBeVisible();
  await expect(page.locator(".ff-user-page .ff-table")).toBeVisible();
}

async function focusWithKeyboard(page: Page, target: Locator) {
  await page.evaluate(() => {
    if (document.activeElement instanceof HTMLElement) {
      document.activeElement.blur();
    }
  });

  for (let index = 0; index < 30; index += 1) {
    await page.keyboard.press("Tab");
    if (await target.evaluate((element) => document.activeElement === element)) {
      return;
    }
  }

  throw new Error("无法通过键盘 Tab 顺序聚焦目标元素");
}

// 等元素上的过渡动画结束再读样式，避免读到过渡开始前的旧值
async function settledCss(target: Locator, property: string) {
  return target.evaluate(async (element, name) => {
    getComputedStyle(element).getPropertyValue(name);
    await Promise.all(element.getAnimations().map((animation) => animation.finished));
    return getComputedStyle(element).getPropertyValue(name);
  }, property);
}

test.describe("现代化壳层 smoke", () => {
  test("桌面端保持三种布局、TagsView、动态路由和暗色主题", async ({ page }) => {
    await installShellMocks(page);
    await setPreferences(page, {
      "vea:ui:layout": "left",
      "vea:ui:show_tags_view": "true",
      "vea:ui:theme": "light",
    });
    await login(page);

    await expect(page.locator(".layout-left .layout__sidebar")).toBeVisible();
    await expect(page.locator("main.app-main")).toBeVisible();
    await expect(page.locator(".tags-container")).toBeVisible();
    const tags = page.locator(".tags-container");
    const userTag = tags.getByRole("link", { name: "用户管理" });
    await expect(userTag).toHaveAttribute("aria-current", "page");
    await expect(userTag).toHaveCSS("height", "30px");
    await expect(userTag).toHaveCSS("border-style", "solid");
    await expect(tags).toHaveCSS("border-bottom-style", "solid");
    await expect(tags).toHaveCSS("background-color", "rgb(255, 255, 255)");
    await expect(userTag).toHaveCSS("border-radius", "8px");
    await focusWithKeyboard(page, userTag);
    await expect(userTag).toBeFocused();
    await expect(userTag).toHaveCSS("outline-style", "solid");

    await expect(page.getByRole("combobox", { name: "搜索菜单" })).toBeVisible();
    for (const accessibleName of [
      "切换主题",
      "进入全屏",
      "切换语言",
      "通知消息",
      "用户菜单",
      "系统设置",
    ]) {
      await expect(page.getByRole("button", { name: accessibleName, exact: true })).toBeVisible();
    }

    const keywordInput = page.getByPlaceholder("用户名/昵称/拼音/手机号");
    await keywordInput.fill("缓存探针");
    await tags.getByRole("link", { name: "首页" }).press("Enter");
    await expect(page).toHaveURL(/\/dashboard/);
    await userTag.press("Enter");
    await expect(keywordInput).toHaveValue("缓存探针");

    await userTag.click({ button: "right" });
    await page.getByRole("menuitem", { name: "刷新" }).click();
    await expect(keywordInput).toHaveValue("");

    await userTag.click({ button: "right" });
    await page.getByRole("menuitem", { name: "关闭", exact: true }).click();
    await expect(page).toHaveURL(/\/dashboard/);
    await expect(userTag).toHaveCount(0);

    await page.goto("/system/users");
    await expect(page.locator(".ff-user-page .ff-table")).toBeVisible();

    await switchLayout(page, "top");
    await expect(page.locator(".layout-top .el-menu--horizontal")).toBeVisible();
    await page.locator(".layout-top .el-sub-menu__title", { hasText: "系统管理" }).hover();
    const topMenuPopup = page.locator(".el-menu--popup:visible");
    await expect(topMenuPopup).toBeVisible();
    await expect(topMenuPopup).toHaveCSS("min-width", "160px");
    expect(
      await topMenuPopup.evaluate((element) => getComputedStyle(element).backgroundColor)
    ).not.toBe("rgba(0, 0, 0, 0)");

    await switchLayout(page, "mix");
    await expect(page.locator(".layout-mix .layout__sidebar--left")).toBeVisible();

    await page.evaluate(() => localStorage.setItem("vea:ui:theme", "dark"));
    await page.reload();
    await expect(page.locator("html")).toHaveClass(/dark/);
    await expect(page.locator("main.app-main")).toBeVisible();
    const sidebarTitle = page.locator(".layout-mix .sidebar-title");
    await expect(sidebarTitle).toBeVisible();
    expect(
      await sidebarTitle.evaluate((element) => getComputedStyle(element).webkitTextFillColor)
    ).not.toBe("rgba(0, 0, 0, 0)");
  });

  test("导航栏内联菜单搜索支持快捷键和键盘选择，聚焦展开不挤压顶部菜单", async ({ page }) => {
    await installShellMocks(page);
    await setPreferences(page, {
      "vea:ui:layout": "left",
      "vea:ui:show_tags_view": "true",
      "vea:ui:theme": "light",
    });
    await login(page);

    const search = page.getByRole("combobox", { name: "搜索菜单" });
    const results = page.getByRole("listbox", { name: "搜索结果" });
    const history = page.getByRole("listbox", { name: "搜索历史" });
    await expect(search).toHaveAttribute("aria-expanded", "false");

    await page.keyboard.press("ControlOrMeta+k");
    await expect(search).toBeFocused();

    await search.fill("角色");
    await expect(results.getByRole("option", { name: "角色管理" })).toBeVisible();
    await expect(search).toHaveAttribute("aria-expanded", "true");
    await search.press("Enter");
    await expect(page).toHaveURL(/\/system\/roles/);
    await expect(search).toHaveValue("");
    await expect(results).toBeHidden();

    // 空关键字展示历史，Delete 删除高亮的历史项
    await search.click();
    await expect(history.getByRole("option", { name: "角色管理" })).toBeVisible();
    await search.press("ArrowDown");
    await search.press("Delete");
    await expect(history).toBeHidden();

    await search.fill("用户");
    await expect(results).toBeVisible();
    await search.press("Escape");
    await expect(results).toBeHidden();
    await expect(search).toBeFocused();
    await expect(search).toHaveValue("用户");

    // 隐藏路由（个人中心）不进菜单搜索
    await search.fill("个人中心");
    await expect(page.getByText("无匹配菜单")).toBeVisible();
    await expect(search).toHaveAttribute("aria-expanded", "false");

    // 鼠标点选项：按下不会让输入框先失焦把面板收掉
    await search.fill("用户");
    await results.getByRole("option", { name: "用户管理" }).click();
    await expect(page).toHaveURL(/\/system\/users/, { timeout: 20000 });
    await expect(results).toBeHidden();

    await switchLayout(page, "top");
    const topMenuItem = page.locator(
      ".layout-top .el-menu--horizontal > .el-sub-menu > .el-sub-menu__title",
      { hasText: "系统管理" }
    );
    const searchSlot = page.locator(".layout-top .navbar-actions__search");
    await expect(topMenuItem).toBeVisible();
    const menuItemBox = await topMenuItem.boundingBox();
    const searchSlotBox = await searchSlot.boundingBox();

    await page.keyboard.press("ControlOrMeta+k");
    await expect(search).toBeFocused();
    // 胶囊向左展开盖住左侧内容，文档流里的占位和顶部菜单都不动
    expect(await settledCss(page.locator(".layout-top .menu-search__field"), "width")).toBe(
      "260px"
    );
    await expect(topMenuItem).toBeVisible();
    expect(await topMenuItem.boundingBox()).toEqual(menuItemBox);
    expect(await searchSlot.boundingBox()).toEqual(searchSlotBox);
  });

  test("顶栏主题切换、页签工具区、内容最大化和收起侧栏悬停预览", async ({ page }) => {
    await installShellMocks(page);
    await setPreferences(page, {
      "vea:ui:layout": "left",
      "vea:ui:show_tags_view": "true",
      "vea:ui:theme": "light",
    });
    await login(page);

    const html = page.locator("html");
    const themeToggle = page.getByRole("button", { name: "切换主题" });
    await themeToggle.click();
    await expect(html).toHaveClass(/dark/);
    await themeToggle.click();
    await expect(html).not.toHaveClass(/dark/);

    const tags = page.locator(".tags-container");
    await expect(tags.getByRole("button", { name: "刷新当前页" })).toBeVisible();
    const keywordInput = page.getByPlaceholder("用户名/昵称/拼音/手机号");
    await keywordInput.fill("刷新探针");
    await tags.getByRole("button", { name: "刷新当前页" }).click();
    await expect(keywordInput).toHaveValue("");

    const sidebar = page.locator(".layout-left .layout__sidebar");
    await tags.getByRole("button", { name: "内容最大化" }).click();
    await expect(sidebar).toBeHidden();
    await expect(page.locator(".layout-left .navbar")).toBeHidden();
    await expect(tags.getByRole("button", { name: "退出最大化" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(sidebar).toBeVisible();
    await expect(tags.getByRole("button", { name: "内容最大化" })).toBeVisible();

    // 收起后悬停侧栏：侧栏浮出展开，主内容不跟着移动
    await page.locator(".layout-left .navbar").getByRole("button", { name: "收起导航" }).click();
    const main = page.locator(".layout-left .layout__main");
    await expect.poll(async () => (await sidebar.boundingBox())?.width ?? 0).toBeLessThan(80);
    const mainLeft = (await main.boundingBox())?.x ?? 0;
    await sidebar.hover();
    await expect.poll(async () => (await sidebar.boundingBox())?.width ?? 0).toBeGreaterThan(200);
    await expect(sidebar.getByText("用户管理")).toBeVisible();
    expect((await main.boundingBox())?.x ?? -1).toBe(mainLeft);
    await page.mouse.move(900, 500);
    await expect.poll(async () => (await sidebar.boundingBox())?.width ?? 0).toBeLessThan(80);
    // 悬停预览不改写持久化的收起状态
    expect(await page.evaluate(() => localStorage.getItem("vea:app:sidebar_status"))).toContain(
      "closed"
    );
  });

  test("双列布局：图标栏切换一级菜单，第二列显示子菜单并可收起，移动端退化为左侧布局", async ({
    page,
  }) => {
    await installShellMocks(page);
    await setPreferences(page, {
      "vea:ui:layout": "left",
      "vea:ui:show_tags_view": "true",
      "vea:ui:theme": "light",
    });
    await login(page);
    await switchLayout(page, "double");

    const rail = page.locator(".layout-double .layout-double__rail");
    const panel = page.locator(".layout-double #layout-sidebar");
    const main = page.locator(".layout-double .layout__main");
    await expect(rail.getByRole("button", { name: "首页" })).toBeVisible();
    await expect(rail.getByRole("button", { name: "系统管理" })).toHaveAttribute(
      "aria-current",
      "true"
    );
    await expect(panel.getByText("角色管理")).toBeVisible();

    await panel.getByText("角色管理").click();
    await expect(page).toHaveURL(/\/system\/roles/);

    // 首页只有一个可见子菜单，直接跳转并收起第二列
    await rail.getByRole("button", { name: "首页" }).click();
    await expect(page).toHaveURL(/\/dashboard/);
    await expect(panel).toHaveAttribute("aria-hidden", "true");

    await rail.getByRole("button", { name: "系统管理" }).click();
    await expect(page).toHaveURL(/\/system\/users/, { timeout: 20000 });
    await expect(panel).not.toHaveAttribute("aria-hidden");
    // 第二列展开有 margin-left 过渡，等布局稳定后再取参照坐标
    await expect.poll(async () => (await main.boundingBox())?.x ?? 0).toBeGreaterThan(80);
    const withPanel = (await main.boundingBox())?.x ?? 0;

    await page.locator(".layout-double .navbar").getByRole("button", { name: "收起导航" }).click();
    await expect(panel).toHaveAttribute("aria-hidden", "true");
    await expect.poll(async () => (await main.boundingBox())?.x ?? 0).toBeLessThan(withPanel);

    await page.setViewportSize({ width: 390, height: 844 });
    await expect(page.locator(".layout.layout-left")).toBeVisible();
    await expect(page.locator(".layout-left .layout__sidebar")).toHaveAttribute(
      "aria-hidden",
      "true"
    );
  });

  test("移动端三种布局提供可访问的抽屉导航", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await installShellMocks(page);
    await setPreferences(page, {
      "vea:ui:layout": "top",
      "vea:ui:show_tags_view": "true",
      "vea:ui:theme": "light",
    });
    await login(page);

    await expect(page.locator(".layout-top .layout__mobile-menu")).toHaveAttribute(
      "aria-hidden",
      "true"
    );
    const topToggle = page.getByRole("button", { name: "展开导航" });
    await expect(topToggle).toBeVisible();
    await topToggle.click();
    await expect(page.locator(".layout-top .layout__mobile-menu")).not.toHaveClass(/collapsed/);
    await expect(page.locator(".layout-top .layout__mobile-menu")).not.toHaveAttribute(
      "aria-hidden"
    );
    // 打开抽屉时 Logo 只显示图标，宽度不能跟着侧栏展开到 208px
    expect(
      await settledCss(
        page.locator(".layout-top .layout__header-left .sidebar-logo-container"),
        "width"
      )
    ).toBe("60px");
    await expect(page.getByRole("button", { name: "关闭导航" })).toBeVisible();
    await page.getByRole("button", { name: "关闭导航" }).click();
    await expect(page.locator(".layout-top .layout__mobile-menu")).toHaveClass(/collapsed/);

    await switchLayout(page, "mix");
    const mixSidebar = page.locator(".layout-mix .layout__sidebar--left");
    const mixOverlay = page.locator(".layout-mix .layout__overlay");

    await expect(mixSidebar).toHaveAttribute("aria-hidden", "true");
    await expect(mixSidebar).toHaveCSS("position", "fixed");
    await expect.poll(async () => (await mixSidebar.boundingBox())?.x ?? 0).toBeLessThan(0);

    const mixToggle = page.locator(".layout-mix .layout__header .hamburger-wrapper");
    await expect(mixToggle).toHaveAttribute("aria-label", "展开导航");
    await mixToggle.click();
    await expect(mixToggle).toHaveAttribute("aria-controls", "layout-sidebar");
    await expect(mixSidebar).toHaveAttribute("id", "layout-sidebar");
    await expect(mixSidebar).toBeVisible();
    await expect(mixSidebar).not.toHaveAttribute("aria-hidden");
    await expect(mixSidebar).toHaveCSS("position", "fixed");
    await expect(mixSidebar).toHaveCSS("z-index", "1000");
    await expect.poll(async () => page.evaluate(() => document.body.style.overflow)).toBe("hidden");
    await expect
      .poll(async () => (await mixSidebar.boundingBox())?.x ?? -1)
      .toBeGreaterThanOrEqual(0);
    // 移动端没有顶部菜单，抽屉要给出完整菜单树，才能切到其他一级菜单
    await expect(mixSidebar.getByText("首页")).toBeVisible();
    await expect(mixSidebar.getByText("系统管理")).toBeVisible();
    expect(
      await settledCss(
        page.locator(".layout-mix .layout__header-logo .sidebar-logo-container"),
        "width"
      )
    ).toBe("60px");
    const sidebarToggle = mixSidebar.locator(".layout__sidebar-toggle button");
    await expect(sidebarToggle).toHaveAttribute("aria-label", "收起侧边导航");
    await expect
      .poll(async () =>
        page.evaluate(() => document.activeElement?.closest("#layout-sidebar") !== null)
      )
      .toBe(true);
    await page.keyboard.press("Shift+Tab");
    await expect
      .poll(async () =>
        page.evaluate(() => document.activeElement?.closest("#layout-sidebar") !== null)
      )
      .toBe(true);
    await page.keyboard.press("Tab");
    await expect
      .poll(async () =>
        page.evaluate(() => document.activeElement?.closest("#layout-sidebar") !== null)
      )
      .toBe(true);

    await page.keyboard.press("Escape");
    await expect(mixSidebar).toHaveAttribute("aria-hidden", "true");
    await expect(mixToggle).toBeFocused();
    await expect
      .poll(async () => page.evaluate(() => document.body.style.overflow))
      .not.toBe("hidden");

    await mixToggle.click();
    await sidebarToggle.click();
    await expect(mixSidebar).toHaveAttribute("aria-hidden", "true");
    await expect.poll(async () => (await mixSidebar.boundingBox())?.x ?? 0).toBeLessThan(0);

    await mixToggle.click();
    await expect(mixOverlay).toBeVisible();
    // 390px 移动端视口下，208px 侧栏覆盖了全屏遮罩中心（x=195px），需点击侧栏右侧可见遮罩区
    await mixOverlay.click({ position: { x: 320, y: 400 } });
    await expect(mixSidebar).toHaveAttribute("aria-hidden", "true");
    await expect.poll(async () => (await mixSidebar.boundingBox())?.x ?? 0).toBeLessThan(0);

    await switchLayout(page, "left");
    await expect(page.locator(".layout-left .layout__sidebar")).toHaveAttribute(
      "aria-hidden",
      "true"
    );
    await page.locator(".layout-left .navbar").getByRole("button", { name: "展开导航" }).click();
    await expect(page.locator(".layout-left .layout__sidebar")).not.toHaveAttribute("aria-hidden");
    await expect(page.locator(".layout-left .layout__overlay")).toBeVisible();
  });

  for (const [scenario, avatar] of [
    ["头像地址为空", ""],
    ["头像文件 404", "/media/avatar/missing.png"],
  ] as const) {
    test(`${scenario}时顶栏显示中性头像占位，不露出破图`, async ({ page }) => {
      await page.route("**/media/avatar/missing.png", (route) => route.fulfill({ status: 404 }));
      await installShellMocks(page, { avatar });
      await setPreferences(page, { "vea:ui:layout": "left", "vea:ui:theme": "light" });
      await login(page);

      const userMenu = page.getByRole("button", { name: "用户菜单" });
      await expect(userMenu.locator(".user-profile__avatar")).toBeVisible();
      await expect(userMenu.locator("img")).toHaveCount(0);
    });
  }
});
