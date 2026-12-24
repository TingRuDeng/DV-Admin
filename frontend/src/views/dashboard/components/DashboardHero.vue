<template>
  <section class="dashboard-hero ff-page-shell__hero--dashboard" aria-labelledby="dashboard-title">
    <div class="dashboard-hero__identity">
      <div class="dashboard-hero__avatar">
        <img
          v-if="avatar"
          :src="avatar"
          :alt="`${name} 的头像`"
          width="44"
          height="44"
          decoding="async"
        />
        <span v-else class="dashboard-hero__initial" aria-hidden="true">{{ initial }}</span>
      </div>
      <div class="dashboard-hero__meta">
        <h1 id="dashboard-title" class="dashboard-hero__title">你好，{{ name }}</h1>
      </div>
    </div>

    <p class="dashboard-hero__moment" role="timer">
      <span class="dashboard-hero__date">{{ dateText }}</span>
      <span class="dashboard-hero__time">{{ currentTime }}</span>
    </p>
  </section>
</template>

<script setup lang="ts">
const props = defineProps<{
  name: string;
  avatar?: string;
  currentTime: string;
  dateText: string;
}>();

const initial = computed(() => props.name.trim().charAt(0).toUpperCase() || "A");
</script>
