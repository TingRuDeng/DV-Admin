<template>
  <template v-if="!item.meta || !item.meta.hidden">
    <!--【叶子节点】显示叶子节点或唯一子节点且父节点未配置始终显示 -->
    <template
      v-if="
        // 未配置始终显示，使用唯一子节点替换父节点显示为叶子节点
        (hasOneShowingChild &&
          !item.meta?.alwaysShow &&
          (!onlyOneChild.children || onlyOneChild.noShowingChildren)) ||
        // 即使配置了始终显示，但无子节点，也显示为叶子节点
        (item.meta?.alwaysShow && !item.children)
      "
    >
      <el-menu-item
        :index="resolvePath(onlyOneChild.path)"
        :class="{ 'submenu-title-noDropdown': !isNest }"
      >
        <AppLink
          v-if="onlyOneChild.meta"
          class="menu-item-link"
          :to="{
            path: resolvePath(onlyOneChild.path),
            query: onlyOneChild.meta.params as LocationQueryRaw,
          }"
        >
          <MenuItemContent
            v-if="onlyOneChild.meta"
            :icon="onlyOneChild.meta.icon || item.meta?.icon"
            :title="onlyOneChild.meta.title"
            :show-icon="!isNest"
            :weight="isMenuActive ? 'duotone' : 'regular'"
          />
        </AppLink>
      </el-menu-item>
    </template>

    <!--【非叶子节点】显示含多个子节点的父菜单，或始终显示的单子节点 -->
    <el-sub-menu
      v-else
      :index="resolvePath(item.path)"
      :data-path="item.path"
      :class="{ 'has-active-child': isMenuActive }"
      teleported
    >
      <template #title>
        <MenuItemContent
          v-if="item.meta"
          :icon="item.meta.icon"
          :title="item.meta.title"
          :show-icon="!isNest"
          :weight="isMenuActive ? 'duotone' : 'regular'"
        />
      </template>

      <MenuItem
        v-for="child in item.children"
        :key="child.path"
        :is-nest="true"
        :item="child"
        :base-path="resolvePath(child.path)"
      />
    </el-sub-menu>
  </template>
</template>

<script setup lang="ts">
import MenuItemContent from "./MenuItemContent.vue";

defineOptions({
  name: "MenuItem",
  inheritAttrs: false,
});

import path from "path-browserify";
import type { LocationQueryRaw, RouteRecordRaw } from "vue-router";
import { useRoute } from "vue-router";

import { isExternal } from "@/utils";

const props = defineProps({
  /**
   * 当前路由对象
   */
  item: {
    type: Object as PropType<RouteRecordRaw>,
    required: true,
  },

  /**
   * 父级完整路径
   */
  basePath: {
    type: String,
    required: true,
  },

  /**
   * 是否为嵌套路由
   */
  isNest: {
    type: Boolean,
    default: false,
  },
});

const route = useRoute();

type MenuRoute = RouteRecordRaw & { noShowingChildren?: boolean };

// 菜单树在渲染期间只读取派生状态，不在模板求值中写入 ref，避免触发递归更新。
const visibleChildren = computed(() =>
  (props.item.children ?? []).filter((child: RouteRecordRaw) => !child.meta?.hidden)
);

const hasOneShowingChild = computed(() => visibleChildren.value.length <= 1);

const onlyOneChild = computed<MenuRoute>(() => {
  if (visibleChildren.value.length === 1) {
    return visibleChildren.value[0];
  }

  if (visibleChildren.value.length === 0) {
    return { ...props.item, path: "", noShowingChildren: true } as unknown as MenuRoute;
  }

  // 多子节点时该值不会进入叶子分支，保留父节点可避免模板访问未定义值。
  return props.item as MenuRoute;
});

const activePath = computed(() =>
  typeof route.meta?.activeMenu === "string" && route.meta.activeMenu
    ? route.meta.activeMenu
    : route.path
);

// 当前一级项本身是激活页，或它包含激活的子路由时，图标使用 duotone。
// 递归子组件的 basePath 已是当前节点完整路径，不能再拼接一次 item.path。
const isMenuActive = computed(() => {
  const candidates = [
    resolvePath(""),
    ...visibleChildren.value.map((child) => resolvePath(child.path)),
  ];

  return candidates
    .filter((candidate): candidate is string => Boolean(candidate))
    .some(
      (resolved) =>
        activePath.value === resolved ||
        (resolved !== "/" && activePath.value.startsWith(`${resolved}/`))
    );
});

/**
 * 获取完整路径，适配外部链接
 *
 * @param routePath 路由路径
 * @returns 绝对路径
 */
function resolvePath(routePath: string) {
  if (isExternal(routePath)) return routePath;
  if (isExternal(props.basePath)) return props.basePath;

  // 拼接父路径和当前路径
  return path.resolve(props.basePath, routePath);
}
</script>

<style lang="scss">
html.dark {
  .el-menu-item:hover {
    background-color: $menu-hover;
  }
}

html.sidebar-color-blue {
  .el-menu-item:hover {
    background-color: $menu-hover;
  }
}

// 父菜单 has-active-child 的激活样式由 styles/skins/_menu.scss 统一维护

.menu-item-link {
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
  height: 100%;
  color: inherit;
}

.el-menu--collapse {
  width: $sidebar-width-collapsed;

  /* stylelint-disable-next-line no-descending-specificity */
  > .el-menu-item,
  /* stylelint-disable-next-line no-descending-specificity */
  > .el-sub-menu > .el-sub-menu__title {
    justify-content: center;
    padding: 0 !important;
  }

  > .el-menu-item.submenu-title-noDropdown {
    position: relative;
  }

  > .el-menu-item > .menu-item-link {
    justify-content: center;
  }

  > .el-menu-item > .menu-item-link .menu-title {
    display: none !important;
  }

  > .el-menu-item .el-menu-tooltip__trigger {
    left: 0;
    justify-content: center;
    width: 100%;
    padding: 0 !important;
    transform: none;
  }

  /* stylelint-disable-next-line no-descending-specificity */
  > .el-menu-item .menu-icon {
    margin-right: 0 !important;
  }

  .el-sub-menu {
    overflow: hidden;

    & > .el-sub-menu__title {
      .sub-el-icon {
        margin-left: 19px;
      }

      .el-sub-menu__icon-arrow {
        display: none;
      }
    }

    & > .el-sub-menu__title > span {
      display: inline-block;
      visibility: hidden;
      width: 0;
      height: 0;
      margin-left: 0 !important;
      overflow: hidden;
    }

    /* stylelint-disable-next-line no-descending-specificity */
    & > .el-sub-menu__title .menu-icon {
      margin-right: 0 !important;
    }
  }
}
</style>
