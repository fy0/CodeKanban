<script setup lang="ts">
import { computed } from 'vue';

const props = defineProps<{ threadId: string }>();
const colors = ['#7c60db', '#098985', '#4279d4', '#c16a26', '#c24f87', '#588434'];
const color = computed(() => {
  let hash = 0;
  for (const char of props.threadId) hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
  return colors[hash % colors.length];
});
</script>

<template>
  <span class="agent-avatar" aria-hidden="true" :style="{ '--agent-color': color }">
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.8"
      stroke-linecap="round"
    >
      <path d="M12 7V4H9m-6 8v3m18-3v3" />
      <rect x="5.5" y="7" width="13" height="12" rx="4" />
      <path d="M10 12v2m4-2v2" stroke-width="2" />
    </svg>
  </span>
</template>

<style scoped>
.agent-avatar {
  display: inline-grid;
  flex: none;
  place-items: center;
  width: var(--agent-avatar-size, 28px);
  aspect-ratio: 1;
  border-radius: 30%;
  color: color-mix(in srgb, var(--agent-color) 77%, var(--app-text-primary, #192331));
  background: color-mix(in srgb, var(--agent-color) 13%, transparent);
}
.agent-avatar svg {
  width: 74%;
}
</style>
