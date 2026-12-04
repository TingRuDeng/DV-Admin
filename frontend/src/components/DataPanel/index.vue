<template>
  <section class="ff-data-panel">
    <!-- 无标题且无动作时不渲染空表头，避免数据卡片顶部多出一条空白 -->
    <header v-if="title || $slots.title || $slots.actions" class="ff-data-panel__header">
      <div v-if="title || $slots.title" class="ff-data-panel__title">
        <slot name="title">
          <span>{{ title }}</span>
        </slot>
      </div>
      <div v-if="$slots.actions" class="ff-data-panel__actions">
        <slot name="actions" />
      </div>
    </header>

    <div class="ff-data-panel__body">
      <slot />
    </div>

    <footer v-if="$slots.footer" class="ff-data-panel__footer">
      <slot name="footer" />
    </footer>
  </section>
</template>

<script setup lang="ts">
defineProps<{
  title?: string;
}>();
</script>
