<template>
  <div v-if="!params || params.length === 0">
    <el-button
      type="success"
      plain
      class="ff-button-success"
      @click="params = [{ key: '', value: '' }]"
    >
      添加路由参数
    </el-button>
  </div>

  <div v-else>
    <div v-for="(item, index) in params" :key="index" class="flex items-center gap-2 mb-2">
      <el-input v-model="item.key" placeholder="参数名" style="width: 100px" />

      <span class="text-[var(--ff-color-text-secondary)]">=</span>

      <el-input v-model="item.value" placeholder="参数值" style="width: 100px" />

      <button
        v-if="params.indexOf(item) === params.length - 1"
        type="button"
        class="ff-inline-icon-button ff-inline-icon-button--success"
        title="新增一行路由参数"
        aria-label="新增一行路由参数"
        @click="params.push({ key: '', value: '' })"
      >
        <AppIcon name="plus" :size="18" />
      </button>
      <button
        type="button"
        class="ff-inline-icon-button ff-inline-icon-button--danger"
        title="删除该路由参数"
        aria-label="删除该路由参数"
        @click="params.splice(params.indexOf(item), 1)"
      >
        <AppIcon name="trash" :size="18" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
type MenuRouteParam = {
  key: string;
  value: string;
};

const params = defineModel<MenuRouteParam[] | undefined>({ required: true });
</script>
