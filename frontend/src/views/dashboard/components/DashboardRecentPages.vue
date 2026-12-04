<template>
  <section
    v-if="recentPages.length"
    class="dashboard-recent"
    aria-labelledby="dashboard-recent-title"
  >
    <h2 id="dashboard-recent-title" class="dashboard-section__title">最近访问</h2>
    <div class="dashboard-recent__list">
      <button
        v-for="(item, index) in recentPages"
        :key="item.path"
        type="button"
        class="dashboard-pill"
        :style="{ '--i': index }"
        @click="emit('navigate', item.path)"
      >
        <AppIcon :name="item.icon || 'clock'" :size="15" :stroke-width="1.6" />
        <span class="dashboard-pill__title">{{ item.title }}</span>
        <AppIcon name="arrow-up-right" :size="13" class="dashboard-pill__arrow" />
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import AppIcon from "@/components/AppIcon/index.vue";
import type { DashboardQuickAction } from "./DashboardQuickActions.vue";

defineProps<{
  recentPages: DashboardQuickAction[];
}>();

const emit = defineEmits<{
  navigate: [path: string];
}>();
</script>
