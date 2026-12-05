<template>
  <BaseLayout>
    <!-- 顶部菜单栏 -->
    <div class="layout__header">
      <div class="layout__header-left">
        <!-- Logo -->
        <AppLogo v-if="isShowLogo" :collapse="isLogoCollapsed" />
        <Hamburger
          v-if="isMobile"
          :is-active="isSidebarOpen"
          controls="layout-sidebar"
          @toggle-click="toggleSidebar"
        />
        <!-- 菜单 -->
        <BasicMenu v-if="!isMobile" :data="routes" menu-mode="horizontal" base-path="" />
      </div>
      <!-- 操作按钮 -->
      <div class="layout__header-right">
        <NavbarActions />
      </div>
    </div>

    <aside
      v-if="isMobile"
      id="layout-sidebar"
      class="layout__mobile-menu"
      tabindex="-1"
      :class="{ 'layout__mobile-menu--collapsed': !isSidebarOpen }"
      aria-label="主导航"
      :aria-hidden="!isSidebarOpen ? 'true' : undefined"
      :inert="!isSidebarOpen"
    >
      <el-scrollbar>
        <BasicMenu :data="routes" base-path="" />
      </el-scrollbar>
    </aside>

    <!-- 主内容区 -->
    <div :class="{ hasTagsView: isShowTagsView }" class="layout__main">
      <TagsView v-if="isShowTagsView" />
      <AppMain />
    </div>
  </BaseLayout>
</template>

<script setup lang="ts">
import { useLayout } from "@/composables/layout/useLayout";
import { useLayoutMenu } from "@/composables/layout/useLayoutMenu";
import BaseLayout from "../base/index.vue";
import AppLogo from "../../components/AppLogo/index.vue";
import BasicMenu from "../../components/Menu/BasicMenu.vue";
import NavbarActions from "../../components/NavBar/components/NavbarActions.vue";
import TagsView from "../../components/TagsView/index.vue";
import AppMain from "../../components/AppMain/index.vue";
import Hamburger from "@/components/Hamburger/index.vue";

// 布局相关参数
const { isShowTagsView, isShowLogo, isMobile, isSidebarOpen, toggleSidebar } = useLayout();

// 菜单相关
const { routes } = useLayoutMenu();

// 响应式窗口尺寸
const { width } = useWindowSize();

// 只有在小屏设备（移动设备）时才折叠Logo（只显示图标，隐藏文字）
const isLogoCollapsed = computed(() => isMobile.value || width.value < 768);
</script>

<style lang="scss" scoped>
.layout {
  &__header {
    position: sticky;
    top: 0;
    z-index: 999;
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    height: $navbar-height;

    &-left {
      display: flex;
      flex: 1;
      align-items: center;
      min-width: 0; // 允许flex收缩
      height: 100%;

      // Logo样式由AppLogo组件的全局样式控制
      :deep(.logo) {
        flex-shrink: 0; // 防止Logo被压缩
        height: 100%;
      }
    }

    &-right {
      display: flex;
      flex-shrink: 0; // 防止操作按钮被压缩
      align-items: center;
      height: 100%;
      padding: 0; // 顶栏自身已留 --ff-shell-gutter，动作区不再二次内缩
    }

    // 菜单容器；菜单项的胶囊形状和激活态由 skins/_menu.scss 统一提供
    :deep(.el-menu--horizontal) {
      flex: 1;
      min-width: 0; // 允许菜单收缩
      height: 100%;
      overflow: hidden; // 防止菜单溢出
      background-color: transparent;
      border: none;

      // 修复子菜单弹出位置
      .el-menu--popup {
        min-width: 160px;
      }
    }
  }

  &__main {
    height: calc(100vh - $navbar-height);
    overflow-y: auto;
    background: transparent;
  }

  &__mobile-menu {
    position: fixed;
    top: $navbar-height;
    bottom: 0;
    left: 0;
    z-index: 1001;
    width: $sidebar-width;
    overflow: hidden;
    transition: transform var(--ff-duration-base) var(--ff-ease-standard);

    &--collapsed {
      transform: translateX(-$sidebar-width);
    }

    :deep(.el-scrollbar) {
      height: 100%;
    }
  }
}

@media (max-width: 991px) {
  .layout__header-left {
    flex: 0 1 auto;
  }
}

// 当存在TagsView时的样式调整
.hasTagsView {
  :deep(.app-main) {
    height: calc(100vh - $navbar-height - $tags-view-height) !important;
  }
}
</style>
