<template>
  <el-breadcrumb class="flex-y-center">
    <el-breadcrumb-item v-for="(item, index) in breadcrumbs" :key="item.path">
      <span
        v-if="item.redirect === 'noredirect' || index === breadcrumbs.length - 1"
        class="breadcrumb-item__label color-gray-400"
      >
        {{ translateRouteTitle(item.meta.title) }}
      </span>
      <a
        v-else
        class="breadcrumb-item__label"
        :href="resolveLinkHref(item)"
        @click.prevent="handleLink(item)"
      >
        {{ translateRouteTitle(item.meta.title) }}
      </a>
    </el-breadcrumb-item>
  </el-breadcrumb>
</template>

<script setup lang="ts">
import type { RouteLocationMatched, RouteLocationRaw, RouteLocationResolved } from "vue-router";
import { compile } from "path-to-regexp";
import router from "@/router";
import { translateRouteTitle } from "@/utils/i18n";
import { createLogger } from "@/utils/logger";

type BreadcrumbRoute = Pick<
  RouteLocationMatched,
  "path" | "name" | "meta" | "redirect" | "children"
>;

const DASHBOARD_BREADCRUMB: BreadcrumbRoute = {
  path: "/dashboard",
  name: "Dashboard",
  meta: { title: "dashboard" },
  redirect: undefined,
  children: [],
};

const breadcrumbLogger = createLogger("Breadcrumb");

const currentRoute = useRoute();
const pathCompile = (path: string) => {
  const { params } = currentRoute;
  const toPath = compile(path);
  return toPath(params);
};

const breadcrumbs = ref<BreadcrumbRoute[]>([]);

function getBreadcrumb() {
  let matched: BreadcrumbRoute[] = currentRoute.matched.filter(
    (item) => item.meta && item.meta.title
  );
  const first = matched[0];
  if (!isDashboard(first)) {
    matched = [DASHBOARD_BREADCRUMB].concat(matched);
  }
  breadcrumbs.value = matched.filter((item) => {
    return item.meta && item.meta.title && item.meta.breadcrumb !== false;
  });
}

function isDashboard(route: BreadcrumbRoute | undefined) {
  const name = route && route.name;
  if (!name) {
    return false;
  }
  return name.toString().trim().toLocaleLowerCase() === "Dashboard".toLocaleLowerCase();
}

function handleLink(item: BreadcrumbRoute) {
  const { redirect, path } = item;
  if (redirect) {
    const target = resolveRedirect(redirect);
    if (isReachableTarget(target)) {
      router.push(target).catch((err) => {
        breadcrumbLogger.warn("面包屑重定向跳转失败:", err);
      });
      return;
    }
    const fallback = findFirstReachableChild(item, item.path);
    if (!fallback) return;
    router.push(fallback).catch((err) => {
      breadcrumbLogger.warn("面包屑子路由回退失败:", err);
    });
    return;
  }
  router.push(pathCompile(path)).catch((err) => {
    breadcrumbLogger.warn("面包屑路径跳转失败:", err);
  });
}

function resolveRedirect(redirect: NonNullable<BreadcrumbRoute["redirect"]>): RouteLocationRaw {
  if (typeof redirect === "function") {
    return redirect(currentRoute, currentRoute);
  }
  return redirect;
}

function isReachableResolved(resolved: RouteLocationResolved) {
  if (!resolved.matched.length) return false;
  return !resolved.matched.some(
    (record) => record.name === "NotFound" || record.path.includes("pathMatch")
  );
}

function isReachableTarget(target: RouteLocationRaw) {
  try {
    return isReachableResolved(router.resolve(target));
  } catch {
    return false;
  }
}

function joinChildPath(parentPath: string, childPath: string) {
  if (childPath.startsWith("/")) return childPath;
  const base = parentPath.endsWith("/") ? parentPath.slice(0, -1) : parentPath;
  return `${base}/${childPath}`.replace(/\/+/g, "/");
}

function findFirstReachableChild(
  item: BreadcrumbRoute,
  parentPath: string
): RouteLocationRaw | undefined {
  for (const child of item.children ?? []) {
    if (child.meta?.hidden) continue;
    const childPath = joinChildPath(parentPath, child.path);
    if (child.children?.length) {
      const nested = findFirstReachableChild(child as BreadcrumbRoute, childPath);
      if (nested) return nested;
      continue;
    }
    if (isReachableTarget(childPath)) return childPath;
  }
  return undefined;
}

function resolveLinkHref(item: BreadcrumbRoute) {
  if (item.redirect && item.redirect !== "noredirect") {
    const target = resolveRedirect(item.redirect);
    if (typeof target === "string") return target;
    if (target && typeof target === "object" && "path" in target && target.path) {
      return String(target.path);
    }
  }
  return item.path;
}

watch(
  () => currentRoute.path,
  (path) => {
    if (path.startsWith("/redirect/")) {
      return;
    }
    getBreadcrumb();
  }
);

onBeforeMount(() => {
  getBreadcrumb();
});
</script>

<style lang="scss" scoped>
.breadcrumb-item__label {
  display: inline-flex;
  align-items: center;
}
// 覆盖 element-plus 的样式
.el-breadcrumb__inner,
.el-breadcrumb__inner a {
  font-weight: 400 !important;
}
</style>
