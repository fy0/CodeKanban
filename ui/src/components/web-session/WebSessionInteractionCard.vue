<template>
  <section
    ref="card"
    class="interaction-card"
    :class="`state-${state}`"
    :aria-labelledby="titleId"
    :aria-busy="state === 'submitting'"
  >
    <header class="interaction-header">
      <h3 :id="titleId" ref="heading" tabindex="-1" data-interaction-heading>
        <span
          :class="{
            'timeline-search-role-highlight': searchMatch,
            'timeline-search-role-highlight-active': searchActive,
          }"
          >{{ title }}</span
        >
      </h3>
      <span class="interaction-status" role="status">{{ status }}</span>
      <time v-if="time" class="interaction-time" :title="timeTitle">{{ time }}</time>
    </header>
    <div class="interaction-body">
      <slot />
      <p v-if="error" class="interaction-error" role="alert">{{ error }}</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { nextTick, ref, useId, watch } from 'vue';

const props = defineProps<{
  title: string;
  state: string;
  status: string;
  time?: string;
  timeTitle?: string;
  error?: string;
  searchMatch?: boolean;
  searchActive?: boolean;
}>();

const titleId = useId();
const card = ref<HTMLElement>();
const heading = ref<HTMLElement>();

watch(
  () => props.state,
  async state => {
    if (state === 'waiting' || state === 'submitting') return;
    const focused = document.activeElement;
    if (!focused || !card.value?.contains(focused)) return;
    await nextTick();
    if (!focused.isConnected && document.activeElement === document.body) {
      heading.value?.focus({ preventScroll: true });
    }
  }
);
</script>

<style scoped>
.interaction-card {
  --interaction-accent: var(--app-text-muted, #666);
  box-sizing: border-box;
  inline-size: min(100%, 860px);
  min-width: 0;
  overflow: hidden;
  background: var(--app-surface-raised, #fff);
  border: 1px solid var(--app-border, #e3e3e3);
  border-left: 3px solid var(--interaction-accent);
  border-radius: min(var(--ck-radius, 10px), 12px);
  box-shadow: 0 2px 10px var(--app-shadow-subtle, rgba(15, 23, 42, 0.05));
  color: var(--app-text-primary, inherit);
}
.interaction-card:is(.state-waiting, .state-submitting) {
  --interaction-accent: color-mix(
    in srgb,
    var(--app-warning, #9a580b) 65%,
    var(--app-text-primary)
  );
}
.interaction-card:is(.state-answered, .state-approved) {
  --interaction-accent: color-mix(
    in srgb,
    var(--app-success, #24704a) 65%,
    var(--app-text-primary)
  );
}
.interaction-card.state-rejected {
  --interaction-accent: var(--app-error, #ab3c38);
}
.interaction-header {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px 10px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--app-border, #e3e3e3);
}
.interaction-header h3 {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
}
.interaction-status {
  font-size: 11px;
  font-weight: 400;
  color: var(--interaction-accent);
}
.interaction-time {
  margin-inline-start: auto;
  font-size: 11px;
  color: var(--app-text-muted, #666);
  font-variant-numeric: tabular-nums;
}
.interaction-body {
  padding: 12px 14px;
  overflow-wrap: anywhere;
}
.interaction-error {
  margin: 8px 0 0;
  color: var(--app-error, #ab3c38);
  font-size: 12px;
}
.interaction-body :deep(.question-card.is-embedded) {
  padding: 0;
  background: transparent;
  border: 0;
  border-radius: 0;
  box-shadow: none;
}
.interaction-body :deep(.is-embedded .question-card-footer) {
  justify-content: flex-end;
  flex-wrap: wrap;
}
</style>
