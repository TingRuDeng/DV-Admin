import { existsSync, readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { compile } from "sass";
import { describe, expect, it } from "vitest";

describe("style governance entrypoint", () => {
  it("compiles layered styles and exposes the shared page-shell hooks", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;

    expect(css).toContain(".ff-page-shell");
    expect(css).toContain("--ff-color-bg-page");
    expect(css).toContain("linear-gradient(135deg");
  });

  it("keeps absorbed Element Plus base rules in the active layered graph", () => {
    const entrySource = readFileSync(resolve(process.cwd(), "src/styles/index.scss"), "utf8");
    const entryLayers = [...entrySource.matchAll(/@use\s+"\.\/([^"]+)";/g)].map(
      (match) => match[1]
    );
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;

    expect(entryLayers).toEqual([
      "tokens",
      "theme",
      "element-plus",
      "foundation",
      "skins",
      "pages",
      "responsive",
      "minimal-saas",
    ]);
    expect(entrySource).not.toContain("design-system");
    expect(entrySource).not.toContain("element-plus-custom");
    expect(css).toContain(".el-dialog");
    expect(css).toContain("@keyframes ff-dialog-in");
    expect(css).toContain("--el-table-row-hover-bg-color:");
    expect(css).toContain(".el-message-box");
    expect(css).toMatch(/html\.dark\s+\.el-message-box/);
  });

  it("keeps the four-tier button hierarchy and row-action transparency exemption", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;

    expect(css).toContain("html .ff-button-soft-primary.el-button");
    expect(css).toMatch(
      /background-color:\s*color-mix\(\s*in srgb,\s*var\(--el-color-primary\) 10%,\s*#ffffff\s*\)\s*!important/
    );
    expect(css).toContain("html.dark .ff-button-soft-primary.el-button");
    expect(css).toContain("--el-button-bg-color: #ffffff");
    expect(css).toContain("--el-button-bg-color: #1c202a");

    expect(css).toContain(".ff-table .el-button--primary.is-link");
    expect(css).toMatch(
      /background-color:\s*color-mix\(\s*in srgb,\s*var\(--el-color-primary\) 7%,\s*transparent\s*\)\s*!important/
    );
    expect(css).toContain(".ff-table .el-button--danger.is-link");
    expect(css).toMatch(
      /background-color:\s*color-mix\(\s*in srgb,\s*var\(--ff-danger\) 7%,\s*transparent\s*\)\s*!important/
    );

    const codeLinkRule =
      css.match(/\.ff-table \.ff-management-code-link\.el-button\.is-link\s*\{[^}]*\}/)?.[0] ?? "";
    expect(codeLinkRule).toContain("height: auto !important");
    expect(codeLinkRule).toContain("padding: 0 !important");
    expect(codeLinkRule).toContain("background: transparent !important");
    expect(codeLinkRule).toContain("border-color: transparent !important");
  });

  it("drives column control surfaces from theme tokens", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;
    const columnSource = readFileSync(
      resolve(process.cwd(), "src/components/ColumnSelector/index.vue"),
      "utf8"
    );

    expect(css).toContain("--ff-control-surface: #ffffff");
    expect(css).toContain("--ff-control-surface: #1c202a");

    expect(columnSource).toContain("background-color: var(--ff-control-surface)");
    expect(columnSource).not.toContain(":global(html.dark)");
    expect(columnSource).not.toContain("background-color: #ffffff");
  });

  it("keeps _minimal-saas.scss as a compatibility shim instead of the primary rule dump", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).toContain("Temporary compatibility layer");
    expect(source).not.toContain(".minimal-btn {");
  });

  it("keeps layout chrome selectors out of the compatibility shim", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).not.toContain(".navbar,\n.layout-header");
    expect(source).not.toContain(".sidebar-logo-link");
    expect(source).not.toContain(".layout__sidebar");
    expect(source).not.toContain(".navbar-actions__item");
    expect(source).not.toContain(".user-profile__avatar");
  });

  it("moves active dialog, tag, and panel aliases out of the compatibility shim", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).not.toContain(".minimal-dialog");
    expect(source).not.toContain(".minimal-tag");
    expect(source).not.toContain(".minimal-search-container");
    expect(source).not.toContain(".minimal-data-container");
  });

  it("keeps legacy form, pagination, and glass aliases out of the compatibility shim", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).not.toContain(".minimal-form");
    expect(source).not.toContain(".minimal-pagination");
    expect(source).not.toContain(".glass-panel");
  });

  it("moves minimal button, input, and table aliases into the skin layer", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).not.toContain(".minimal-btn");
    expect(source).not.toContain(".minimal-input");
    expect(source).not.toContain(".minimal-table");
  });

  it("moves active menu and tree skins out of the compatibility shim", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).not.toContain(".transparent-tree");
    expect(source).not.toContain(".el-menu {\n");
    expect(source).not.toContain(".el-menu-item,\n.el-sub-menu__title");
    expect(source).not.toContain(".el-menu-item:hover i");
  });

  it("keeps component-level dark fallbacks out of the compatibility shim", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/_minimal-saas.scss"), "utf8");

    expect(source).not.toContain(".el-select__wrapper");
    expect(source).not.toContain(".el-radio__label");
    expect(source).not.toContain(".el-input__wrapper");
    expect(source).not.toContain(".el-pagination button");
    expect(source).not.toContain(".el-popper.is-light");
    expect(source).not.toContain(".el-dropdown-menu__item");
  });

  it("documents the new style layers and page shell usage", () => {
    const source = readFileSync(resolve(process.cwd(), "src/styles/README.md"), "utf8");

    expect(source).toContain("tokens -> theme -> foundation -> skins -> pages");
    expect(source).toContain("PageShell");
    expect(source).toContain("FilterPanel");
    expect(source).toContain("DataPanel");
  });

  it("freezes the compatibility shim behind an explicit legacy whitelist", () => {
    const shimSource = readFileSync(
      resolve(process.cwd(), "src/styles/_minimal-saas.scss"),
      "utf8"
    );
    const readmeSource = readFileSync(resolve(process.cwd(), "src/styles/README.md"), "utf8");

    expect(shimSource).toContain("Legacy shim whitelist");
    expect(readmeSource).toContain("frozen legacy shim");
    expect(readmeSource).toContain("text-fill fallback");
    expect(readmeSource).toContain("brand gradient preservation");
    expect(readmeSource).toContain("utility-class dark fallbacks");
  });

  it("drops dead legacy search and table helpers from the active stylesheet graph", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;

    expect(css).not.toContain(".search-container");
    expect(css).not.toContain(".data-table");
    expect(existsSync(resolve(process.cwd(), "src/styles/pages/_system.scss"))).toBe(false);
  });

  it("keeps legacy minimal and glass aliases out of the active stylesheet graph", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;

    expect(css).not.toContain(".minimal-btn");
    expect(css).not.toContain(".minimal-form");
    expect(css).not.toContain(".minimal-input");
    expect(css).not.toContain(".minimal-table");
    expect(css).not.toContain(".minimal-dialog");
    expect(css).not.toContain(".minimal-tag");
    expect(css).not.toContain(".minimal-search-container");
    expect(css).not.toContain(".minimal-data-container");
    expect(css).not.toContain(".minimal-pagination");
    expect(css).not.toContain(".glass-panel");
  });

  it("keeps table skin overrides free of legacy minimal selectors", () => {
    const tableSkinSource = readFileSync(
      resolve(process.cwd(), "src/styles/skins/_table.scss"),
      "utf8"
    );

    expect(tableSkinSource).not.toContain(".minimal-table");
  });

  it("drives the ff-status-tag primary dot from the accent semantic tone", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;
    const primaryRule =
      css.match(/\.ff-status-tag\.primary,\s*\.ff-status-tag\.el-tag--primary\s*\{[^}]*\}/)?.[0] ??
      "";

    expect(primaryRule).toContain("--ff-status-dot: var(--ff-accent)");
  });

  it("keeps the sticky horizontal scrollbar scoped, tokenized, and keyboard accessible", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;
    const stickySelector =
      css.match(
        /([^{}]*:has\([^{}]*\[style\*="width:"\][^{}]*\))\s*\{\s*position:\s*sticky/
      )?.[1] ?? "";

    expect(stickySelector).toContain(".ff-table--sticky-x");
    expect(stickySelector).toContain(
      "> .el-table__inner-wrapper > .el-table__body-wrapper > .el-scrollbar"
    );

    const stickyTableRule =
      css.match(/html\s+\.ff-table\.el-table\.ff-table--sticky-x[\s\S]*?\{[\s\S]*?\}/)?.[0] ?? "";
    const stickyWrapRule =
      css.match(/\.ff-table-wrap:has\([\s\S]*?\.ff-table--sticky-x[\s\S]*?\)\s*\{[^}]*\}/)?.[0] ??
      "";

    expect(stickyTableRule).toContain("overflow: clip");
    expect(stickyWrapRule).toContain("overflow: clip");
    expect(stickyWrapRule).toContain("> .ff-table.el-table.ff-table--sticky-x");
    expect(stickyWrapRule).toContain(".el-table--scrollable-x");
    expect(css).toContain("overflow: clip");
    expect(css).toMatch(/display:\s*block\s*!important/);
    expect(css).toContain("height: 16px");
    expect(css).toContain("background-color: var(--ff-control-surface)");
    expect(css).toContain("border-top: 1px solid var(--ff-line)");
    expect(css).toContain("background-color: var(--ff-color-text-secondary)");
    expect(css).toContain("background-color: var(--ff-color-text-primary)");
    expect(css).toContain("outline: 2px solid var(--el-color-primary)");
    expect(css).not.toContain("--ff-color-bg-panel-muted");
  });
});

describe("liquid chrome visual system governance", () => {
  const sourceFiles = () =>
    (readdirSync(resolve(process.cwd(), "src"), { recursive: true }) as string[])
      .filter((file) => /\.(vue|ts|scss|css)$/.test(file) && !file.includes("__tests__"))
      .map((file) => ({ file, source: readFileSync(resolve(process.cwd(), "src", file), "utf8") }));

  it("exposes iridescent and glass tokens from the entry stylesheet", () => {
    const css = compile(resolve(process.cwd(), "src/styles/index.scss")).css;

    expect(css).toContain("--ff-iri-a");
    expect(css).toContain("--ff-iri:");
    expect(css).toContain("--ff-on-iri");
    expect(css).toContain("--ff-glass-fx");
    expect(css).toMatch(/@font-face\s*\{\s*font-family: "?Geist"?;/);
  });

  it("self-hosts the Geist fonts together with their license", () => {
    for (const asset of [
      "geist-latin-wght-normal.woff2",
      "geist-mono-latin-wght-normal.woff2",
      "OFL.txt",
    ]) {
      expect(existsSync(resolve(process.cwd(), "src/assets/fonts", asset)), asset).toBe(true);
    }
  });

  it("keeps custom cursors and WebGL canvases out of the app", () => {
    for (const { file, source } of sourceFiles()) {
      expect(source, file).not.toMatch(/cursor:\s*url\(/);
      expect(source, file).not.toMatch(/getContext\(\s*["']webgl/);
    }
  });

  it("confines backdrop-filter to the glass mixin and the popper skin", () => {
    const allowed = new Set(["styles/foundation/_glass.scss", "styles/skins/_popper.scss"]);
    const offenders = sourceFiles()
      .filter(({ source }) => /backdrop-filter\s*:/.test(source))
      .map(({ file }) => file.split("\\").join("/"))
      .filter((file) => !allowed.has(file));

    expect(offenders).toEqual([]);
  });

  it("keeps element-plus and skin overrides free of indigo literals and hover lifts", () => {
    const skinFiles = readdirSync(resolve(process.cwd(), "src/styles/skins"))
      .filter((file) => file.endsWith(".scss"))
      .sort()
      .map((file) => `src/styles/skins/${file}`);
    const styleFiles = ["src/styles/element-plus.scss", ...skinFiles];

    for (const file of styleFiles) {
      const source = readFileSync(resolve(process.cwd(), file), "utf8");

      expect(source, file).not.toMatch(/#6366f1|#4f46e5|#818cf8|99,\s*102,\s*241/i);
      expect(source, file).not.toContain("translateY(-");
    }
  });

  // ADR-0002：壳层只做悬停变色，不做悬停上浮
  it("keeps shell components free of hover lifts", () => {
    const offenders = sourceFiles()
      .filter(
        ({ file }) => file.split("\\").join("/").startsWith("layouts/") && file.endsWith(".vue")
      )
      .filter(({ source }) => source.includes("translateY(-"))
      .map(({ file }) => file);

    expect(offenders).toEqual([]);
  });
});
