import { ComponentSize } from "@/enums/settings/layout-enum";
import { UiDensity } from "@/enums/settings/density-enum";

/**
 * 将任意持久化值归一化为当前支持的两档密度。
 *
 * 兼容旧版 `size="large"`：只有显式舒适值或旧 large 才进入舒适档，其余值回落到紧凑档。
 */
export function normalizeUiDensity(value: unknown): UiDensity {
  if (value === UiDensity.COMFORTABLE || value === ComponentSize.LARGE) {
    return UiDensity.COMFORTABLE;
  }

  return UiDensity.COMPACT;
}

/**
 * 将密度写到根元素的 data-density，CSS 令牌据此切换。
 */
export function applyUiDensity(
  density: unknown,
  root: HTMLElement = document.documentElement
): UiDensity {
  const normalized = normalizeUiDensity(density);
  root.dataset.density = normalized;
  return normalized;
}
