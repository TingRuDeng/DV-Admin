import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  PhCode,
  PhGearSix,
  PhListDashes,
  PhQuestion,
  PhShieldStar,
  PhSquaresFour,
  PhToolbox,
  PhTrash,
  PhWrench,
} from "@phosphor-icons/vue";
import {
  SELECTABLE_APP_ICONS,
  hasAppIcon,
  normalizeMenuIconName,
  resolveAppIcon,
} from "@/components/AppIcon/icon-map";

interface FixtureRecord {
  model: string;
  fields: { icon?: string | null };
}

const SHELL_ONLY_ICONS = [
  "columns",
  "fullscreen",
  "exit-fullscreen",
  "moon",
  "sun",
  "palette",
  "panel-left-close",
  "panel-left-open",
];

const REMOVED_LEGACY_ALIASES = [
  "bar-chart",
  "edit",
  "edit3",
  "layout-dashboard",
  "network",
  "position",
  "refresh-left",
  "x",
  "system",
  "document",
  "notice",
  "log",
  "homepage",
  "close_all",
  "close_other",
  "close_left",
  "close_right",
  "calendar-days",
  "delete",
  "list",
  "shield",
  "user-round",
  "users-round",
];

function assertCanonicalSeedIcons(source: string, icons: string[]) {
  expect(icons.length, source).toBeGreaterThan(0);
  const nonCanonical = icons.filter((icon) => !SELECTABLE_APP_ICONS.includes(icon));
  expect(nonCanonical, source).toEqual([]);
}

// 种子菜单是新环境看到的第一屏，任何一个图标漏配都会在侧栏里显示成问号
function djangoSeedMenuIcons() {
  const fixture = JSON.parse(
    readFileSync(resolve(process.cwd(), "../backend/init_data.json"), "utf8")
  ) as FixtureRecord[];
  return [
    ...new Set(
      fixture
        .filter((record) => record.model === "system.permissions" && record.fields.icon)
        .map((record) => record.fields.icon as string)
    ),
  ];
}

// Django 与 Go 是替代实现，两套菜单种子必须共用同一套规范图标主名
function goSeedMenuIcons() {
  const source = readFileSync(resolve(process.cwd(), "../go-backend/internal/db/seed.go"), "utf8");
  return [...new Set([...source.matchAll(/icon:\s*icon\("([^"]*)"\)/g)].map((match) => match[1]))];
}

describe("menu icon coverage", () => {
  it("only falls back for blank names and does not strip legacy prefixes", () => {
    expect(normalizeMenuIconName("el-icon-User")).toBe("el-icon-User");
    expect(normalizeMenuIconName("i-svg:settings")).toBe("i-svg:settings");
    expect(normalizeMenuIconName("  user  ")).toBe("user");
    expect(normalizeMenuIconName(undefined)).toBe("menu");
    expect(normalizeMenuIconName("")).toBe("menu");
    expect(normalizeMenuIconName("   ")).toBe("menu");
  });

  it("maps canonical icon names to dedicated Phosphor components", () => {
    expect(resolveAppIcon("trash")).toBe(PhTrash);
    expect(resolveAppIcon("dashboard")).toBe(PhSquaresFour);
    expect(resolveAppIcon("settings")).toBe(PhGearSix);
    expect(resolveAppIcon("role")).toBe(PhShieldStar);
    expect(resolveAppIcon("menu")).toBe(PhListDashes);
    expect(resolveAppIcon("api")).toBe(PhToolbox);
    expect(resolveAppIcon("api")).not.toBe(resolveAppIcon("code"));
    expect(resolveAppIcon("api")).not.toBe(resolveAppIcon("wrench"));
    expect(resolveAppIcon("code")).toBe(PhCode);
    expect(resolveAppIcon("wrench")).toBe(PhWrench);
    expect(hasAppIcon("user")).toBe(true);
    expect(hasAppIcon("el-icon-User")).toBe(false);
    expect(hasAppIcon("i-svg:settings")).toBe(false);
    expect(resolveAppIcon("el-icon-User")).toBe(PhQuestion);
    for (const name of ["clock", "rotate-ccw"]) {
      expect(hasAppIcon(name), name).toBe(true);
    }
    for (const name of SHELL_ONLY_ICONS) {
      expect(hasAppIcon(name), name).toBe(true);
    }
  });

  it("does not keep removed legacy aliases", () => {
    expect(REMOVED_LEGACY_ALIASES.filter((name) => hasAppIcon(name))).toEqual([]);
  });

  it("keeps the selectable icon catalog valid and unique", () => {
    expect(new Set(SELECTABLE_APP_ICONS).size).toBe(SELECTABLE_APP_ICONS.length);
    expect(SELECTABLE_APP_ICONS.filter((name) => !hasAppIcon(name))).toEqual([]);
    expect(new Set(SELECTABLE_APP_ICONS.map((name) => resolveAppIcon(name))).size).toBe(
      SELECTABLE_APP_ICONS.length
    );
    expect(SELECTABLE_APP_ICONS).toContain("location");

    const selectableComponents = new Set(SELECTABLE_APP_ICONS.map((name) => resolveAppIcon(name)));
    for (const name of SHELL_ONLY_ICONS) {
      expect(selectableComponents.has(resolveAppIcon(name)), name).toBe(false);
    }
  });

  it("does not globally register every Element Plus icon at startup", () => {
    const source = readFileSync(resolve(process.cwd(), "src/plugins/index.ts"), "utf8");

    expect(source).not.toContain("setupElIcons");
    expect(source).not.toContain("./icons");
  });

  it("maps every seeded menu icon to a canonical selectable icon", () => {
    assertCanonicalSeedIcons("backend/init_data.json", djangoSeedMenuIcons());
    assertCanonicalSeedIcons("go-backend/internal/db/seed.go", goSeedMenuIcons());
  });

  // 页面里写死的 <AppIcon name="..."> 也必须有映射，否则按钮上会出现问号
  it("maps every static AppIcon name used in source", () => {
    const files = (readdirSync(resolve(process.cwd(), "src"), { recursive: true }) as string[])
      .filter((file) => /\.vue$/.test(file) && !file.includes("__tests__"))
      .map((file) => readFileSync(resolve(process.cwd(), "src", file), "utf8"));
    const names = new Set(
      files.flatMap((source) =>
        [...source.matchAll(/<AppIcon[^>]*?\sname="([\w-]+)"/g)].map((match) => match[1])
      )
    );
    expect(names.size).toBeGreaterThan(10);
    expect([...names].filter((name) => !hasAppIcon(name))).toEqual([]);
  });
});
