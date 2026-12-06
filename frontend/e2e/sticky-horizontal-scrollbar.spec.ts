import { expect, test } from "@playwright/test";

/**
 * 组件级真实浏览器验证：只加载应用样式，注入一个带页面级滚动容器的表格结构，
 * 断言吸底横向滚动条贴在滚动容器可见底边，而不是表格内容末尾。
 */
test("吸底横向滚动条在长表格未滚到底时停留在可见区域底部", async ({ page }) => {
  await page.goto("/login");
  await expect(page.locator(".ff-login-page")).toBeVisible();

  await page.evaluate(() => {
    const rows = Array.from(
      { length: 40 },
      (_, row) =>
        `<tr>${Array.from(
          { length: 6 },
          (_, cell) => `<td style="height:32px;border:1px solid #ddd">R${row + 1}C${cell + 1}</td>`
        ).join("")}</tr>`
    ).join("");

    document.body.innerHTML = `
      <div id="sticky-scroll-region" style="height:100vh;overflow-y:auto">
        <div style="height:64px;background:#f3f4f6">toolbar</div>
        <div class="ff-table-wrap" id="sticky-wrap">
          <div class="el-table ff-table ff-table--sticky-x el-table--scrollable-x" id="sticky-table">
            <div class="el-table__inner-wrapper">
              <div class="el-table__body-wrapper">
                <div class="el-scrollbar">
                  <div class="el-scrollbar__wrap" tabindex="0">
                    <div class="el-scrollbar__view">
                      <table style="width:1800px;table-layout:fixed;border-collapse:collapse">
                        <tbody>${rows}</tbody>
                      </table>
                    </div>
                  </div>
                  <div class="el-scrollbar__bar is-horizontal">
                    <div class="el-scrollbar__thumb" style="width:200px;height:10px"></div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div style="height:600px">tail</div>
      </div>
    `;
    document.body.style.margin = "0";
  });

  await expect
    .poll(() =>
      page.evaluate(() => {
        const bar = document.querySelector<HTMLElement>(".el-scrollbar__bar.is-horizontal");
        return bar ? getComputedStyle(bar).position : "";
      })
    )
    .toBe("sticky");

  const measure = () =>
    page.evaluate(() => {
      const region = document.querySelector<HTMLElement>("#sticky-scroll-region")!;
      const wrap = document.querySelector<HTMLElement>("#sticky-wrap")!;
      const contentWrap = document.querySelector<HTMLElement>(".el-scrollbar__wrap")!;
      const table = document.querySelector<HTMLElement>("#sticky-table")!;
      const bar = document.querySelector<HTMLElement>(".el-scrollbar__bar.is-horizontal")!;
      const regionRect = region.getBoundingClientRect();
      const tableRect = table.getBoundingClientRect();
      const barRect = bar.getBoundingClientRect();

      return {
        viewportHeight: window.innerHeight,
        regionBottom: regionRect.bottom,
        tableBottom: tableRect.bottom,
        barTop: barRect.top,
        barBottom: barRect.bottom,
        scrollTop: region.scrollTop,
        scrollWidth: contentWrap.scrollWidth,
        clientWidth: contentWrap.clientWidth,
        barPosition: getComputedStyle(bar).position,
        wrapOverflow: getComputedStyle(wrap).overflow,
        contentOverflowX: getComputedStyle(contentWrap).overflowX,
        tableOverflow: getComputedStyle(table).overflow,
      };
    });

  const initial = await measure();

  expect(initial.scrollTop).toBe(0);
  expect(initial.scrollWidth).toBeGreaterThan(initial.clientWidth);
  expect(initial.wrapOverflow).toBe("clip");
  expect(initial.contentOverflowX).toBe("auto");
  expect(initial.tableOverflow).toBe("clip");
  expect(initial.barPosition).toBe("sticky");
  expect(initial.regionBottom).toBeLessThanOrEqual(initial.viewportHeight + 1);
  expect(initial.tableBottom).toBeGreaterThan(initial.regionBottom + 100);
  expect(Math.abs(initial.barBottom - initial.regionBottom)).toBeLessThanOrEqual(1);
  expect(initial.barTop).toBeLessThan(initial.regionBottom);
  expect(initial.barBottom).toBeLessThan(initial.tableBottom - 100);

  await page.evaluate(() => {
    document.querySelector<HTMLElement>("#sticky-scroll-region")!.scrollTop = 120;
  });

  const scrolled = await measure();

  expect(scrolled.scrollTop).toBe(120);
  expect(scrolled.tableBottom).toBeGreaterThan(scrolled.regionBottom + 100);
  expect(Math.abs(scrolled.barBottom - scrolled.regionBottom)).toBeLessThanOrEqual(1);
  expect(scrolled.barBottom).toBeLessThan(scrolled.tableBottom - 100);

  test.info().annotations.push({
    type: "sticky-measure",
    description: JSON.stringify({ initial, scrolled }),
  });
});
