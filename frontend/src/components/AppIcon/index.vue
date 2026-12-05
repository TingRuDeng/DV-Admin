<template>
  <component
    :is="icon"
    v-bind="$attrs"
    :size="size"
    :weight="weight"
    :aria-label="label || undefined"
    :aria-hidden="label ? undefined : true"
    class="app-icon"
  />
</template>

<script setup lang="ts">
import { computed } from "vue";
import { resolveAppIcon, type AppIconWeight } from "./icon-map";

defineOptions({ inheritAttrs: false });

const props = withDefaults(
  defineProps<{
    name: string;
    size?: number | string;
    weight?: AppIconWeight;
    label?: string;
  }>(),
  {
    size: 18,
    weight: "regular",
    label: undefined,
  }
);

const icon = computed(() => resolveAppIcon(props.name));
</script>
