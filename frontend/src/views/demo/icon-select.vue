<!-- 图标选择器示例 -->
<template>
  <div class="app-container">
    <icon-select v-model="iconName" />
  </div>
</template>

<script setup lang="ts">
// 统一使用 AppIcon 规范主名；选择器同时兼容旧菜单的 el-icon-* / i-svg:* 回显
const iconName = ref("pencil");
</script>
