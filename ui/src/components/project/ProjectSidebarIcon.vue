<template>
  <span
    class="project-initial"
    :class="{ 'is-active': active }"
    :data-kind="kind"
    :style="{ '--initial-color': badge?.color }"
    aria-hidden="true"
  >
    <img v-if="kind === 'image'" :src="label" alt="" />
    <span v-else>{{ label }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import type { ProjectBadge } from '@/utils/projectBadge';
import { projectIconKind } from './projectSidebarIcon';

const props = defineProps<{ badge?: ProjectBadge; icon?: string; active?: boolean }>();
const label = computed(() => props.icon || props.badge?.label || '?');
const kind = computed(() => projectIconKind(label.value));
</script>

<style scoped>
.project-initial {
  display: grid;
  place-items: center;
  grid-template: 100% / 100%;
  width: var(--project-line-height, 16px);
  height: var(--project-line-height, 16px);
  flex: none;
  overflow: hidden;
  white-space: nowrap;
  border-radius: 4px;
  background: color-mix(in srgb, var(--initial-color) 12%, transparent);
  color: color-mix(in srgb, var(--initial-color) 32%, var(--app-text-primary));
  font: 400 12px / 1 var(--ck-font, system-ui, sans-serif);
  user-select: none;
  transition:
    background-color var(--project-motion, 200ms),
    color var(--project-motion, 200ms);
}

.project-initial.is-active {
  background: var(--app-accent);
  color: var(--app-accent-contrast);
}

/* Keep narrow initials like SI as legible as VW in the same 16px square. */
.project-initial[data-kind='single'],
.project-initial[data-kind='pair'] {
  font-family:
    'Cascadia Mono', Consolas, 'SFMono-Regular', 'Liberation Mono', 'PingFang SC',
    'Microsoft YaHei UI', monospace;
  letter-spacing: normal;
}

/* Center Latin initials and emoji without reserving space for descenders. */
.project-initial[data-kind='pair'] span,
.project-initial[data-kind='emoji'] span {
  text-box: trim-both cap alphabetic;
}

.project-initial[data-kind='emoji'],
.project-initial[data-kind='image'] {
  font-size: 11px;
  background: transparent;
}

.project-initial img {
  display: block;
  width: 100%;
  height: 100%;
}
</style>
