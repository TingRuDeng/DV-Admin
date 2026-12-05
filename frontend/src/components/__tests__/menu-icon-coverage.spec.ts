import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  PhCode,
  PhGearSix,
  PhListDashes,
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

// 种子菜单是新环境看到的第一屏，任何一个图标漏配都会在侧栏里显示成问号
function seedMenuIcons() {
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

describe("menu icon coverage", () => {
  it("normalizes IconSelect prefixes", () => {
    expect(normalizeMenuIconName("el-icon-User")).toBe("User");
    expect(normalizeMenuIconName("i-svg:system")).toBe("system");
    expect(normalizeMenuIconName(undefined)).toBe("menu");
    expect(normalizeMenuIconName("")).toBe("menu");
  });

  it("maps corrected and dynamic icon names to dedicated Phosphor components", () => {
    expect(resolveAppIcon("delete")).toBe(PhTrash);
    expect(resolveAppIcon("dashboard")).toBe(PhSquaresFour);
    expect(resolveAppIcon("system")).toBe(PhGearSix);
    expect(resolveAppIcon("role")).toBe(PhShieldStar);
    expect(resolveAppIcon("menu")).toBe(PhListDashes);
    expect(resolveAppIcon("api")).toBe(PhToolbox);
    expect(resolveAppIcon("api")).not.toBe(resolveAppIcon("code"));
    expect(resolveAppIcon("api")).not.toBe(resolveAppIcon("wrench"));
    expect(resolveAppIcon("code")).toBe(PhCode);
    expect(resolveAppIcon("wrench")).toBe(PhWrench);
    expect(hasAppIcon("el-icon-User")).toBe(true);
    expect(resolveAppIcon("el-icon-User")).toBe(resolveAppIcon("user"));
    for (const name of ["align-center", "align-justify", "clock", "rotate-ccw"]) {
      expect(hasAppIcon(name), name).toBe(true);
    }
    for (const name of ["palette", "density", "columns"]) {
      expect(hasAppIcon(name), name).toBe(true);
    }
  });

  it("keeps the selectable icon catalog valid and unique", () => {
    expect(new Set(SELECTABLE_APP_ICONS).size).toBe(SELECTABLE_APP_ICONS.length);
    expect(SELECTABLE_APP_ICONS.filter((name) => !hasAppIcon(name))).toEqual([]);
    expect(new Set(SELECTABLE_APP_ICONS.map((name) => resolveAppIcon(name))).size).toBe(
      SELECTABLE_APP_ICONS.length
    );
    expect(SELECTABLE_APP_ICONS).toContain("location");
  });

  it("does not globally register every Element Plus icon at startup", () => {
    const source = readFileSync(resolve(process.cwd(), "src/plugins/index.ts"), "utf8");

    expect(source).not.toContain("setupElIcons");
    expect(source).not.toContain("./icons");
  });

  it("maps every seeded menu icon to a dedicated icon", () => {
    const icons = seedMenuIcons();
    expect(icons.length).toBeGreaterThan(0);
    const missing = icons.filter((icon) => !hasAppIcon(normalizeMenuIconName(icon)));
    expect(missing).toEqual([]);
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
