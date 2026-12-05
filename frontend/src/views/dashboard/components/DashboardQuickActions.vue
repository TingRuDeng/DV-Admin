<template>
  <section class="dashboard-actions" aria-labelledby="dashboard-actions-title">
    <header class="dashboard-actions__header">
      <h2 id="dashboard-actions-title" class="dashboard-section__title">快捷入口</h2>
    </header>

    <div v-if="items.length" class="dashboard-actions__grid">
      <button
        v-for="item in items"
        :key="item.path"
        type="button"
        class="dashboard-action"
        :title="item.title"
        @click="emit('navigate', item.path)"
      >
        <span class="dashboard-action__icon">
          <AppIcon :name="item.icon || 'menu'" :size="16" weight="duotone" />
        </span>
        <span class="dashboard-action__title">{{ item.title }}</span>
      </button>
    </div>
    <div v-else class="dashboard-actions__empty">暂无可访问入口</div>
  </section>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";

export interface DashboardQuickAction {
  title: string;
  path: string;
  icon?: string;
}

defineProps<{
  items: DashboardQuickAction[];
}>();

const emit = defineEmits<{
  navigate: [path: string];
}>();
</script>
