import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { compileStyle, injectStyle, resetThemeTestDom } from "./theme-style-test-utils";

const retiredUtilityClasses = [
  "text-slate-700",
  "text-slate-400",
  "bg-slate-50",
  "border-slate-100",
  "bg-white",
  "bg-[#f8fafc]",
];

describe("dark theme layout text fill", () => {
  afterEach(resetThemeTestDom);

  it("forces webkit text fill to follow current text color inside dark layout containers", () => {
    const resetCss = compileStyle("src/styles/reset.scss");
    const darkCss = compileStyle("src/styles/theme/_dark.scss");

    injectStyle(`
      html.dark {
        --ff-color-text-regular: rgb(226, 232, 240);
      }
    `);
    injectStyle(resetCss);
    injectStyle(darkCss);

    document.body.innerHTML = `
      <div class="layout-wrapper">
        <div class="layout">
          <span class="layout-text">布局文字</span>
        </div>
        <div class="app-container">
          <span class="app-text">用户数据</span>
        </div>
        <section class="ff-page-shell">
          <span class="shell-text">徽标</span>
        </section>
      </div>
    `;
    document.documentElement.classList.add("dark");

    for (const selector of [".layout-text", ".app-text", ".shell-text"]) {
      const element = document.querySelector(selector) as HTMLSpanElement;
      expect(element, selector).not.toBeNull();
      expect(getComputedStyle(element).getPropertyValue("-webkit-text-fill-color"), selector).toBe(
        "currentColor"
      );
    }
  });
});

describe("retired light utility class guard", () => {
  it("keeps hardcoded light utility classes out of Vue templates", () => {
    const srcDir = resolve(process.cwd(), "src");
    const vueFiles = (readdirSync(srcDir, { recursive: true }) as string[]).filter(
      (file) => file.endsWith(".vue") && !file.includes("__tests__")
    );

    expect(vueFiles.length).toBeGreaterThan(0);

    const offenders = vueFiles.flatMap((file) => {
      const source = readFileSync(resolve(srcDir, file), "utf8");
      return retiredUtilityClasses
        .filter((utility) => source.includes(utility))
        .map((utility) => `${file}: ${utility}`);
    });

    expect(offenders).toEqual([]);
  });
});
