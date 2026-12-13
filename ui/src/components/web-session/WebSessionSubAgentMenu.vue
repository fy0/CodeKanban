<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { NDrawer, NDropdown, NIcon, NPopover } from 'naive-ui';
import {
  ChevronDownOutline,
  ChevronForwardOutline,
  CloseOutline,
  PeopleOutline,
} from '@vicons/ionicons5';
import { useLocale } from '@/composables/useLocale';
import type {
  WebSessionBlock,
  WebSessionLiveSubAgent,
  WebSessionSubAgent,
} from '@/stores/webSession';
import { subAgentStoredSummary } from './webSessionSubAgentActivity';
import { resolveWebSessionSubAgentPopover } from './webSessionSubAgentPopover';
import { subAgentActivityPreviews, subAgentCommandPreview } from './webSessionSubAgentTimeline';
import WebSessionSubAgentAvatar from './WebSessionSubAgentAvatar.vue';
import WebSessionSubAgentConversation from './WebSessionSubAgentConversation.vue';

const props = defineProps<{
  sessionId: string;
  cwd?: string;
  agents: WebSessionSubAgent[];
  activeAgents: WebSessionLiveSubAgent[];
  blocks: WebSessionBlock[];
  showReasoning: boolean;
  isActive: boolean;
}>();
const emit = defineEmits<{
  openTool: [block: WebSessionBlock];
  openAttachment: [attachment: WebSessionBlock['attachments'][number]];
}>();
const { t } = useLocale();
const showMenu = ref(false);
const trigger = ref<HTMLButtonElement>();
const drawer = ref<HTMLElement>();
const selectedId = ref('');
const selected = computed(() => props.agents.find(agent => agent.id === selectedId.value));
const roster = computed(() =>
  resolveWebSessionSubAgentPopover(props.agents, props.activeAgents, props.agents.length)
);
const active = computed(() => roster.value.activeIds.size);
const counts = computed(() =>
  t('webSession.subAgentPopoverTitle', { active: active.value, total: props.agents.length })
);
const options = computed(() =>
  roster.value.items.map(agent => ({
    key: agent.id,
    label: agent.title,
    disabled: agent.id === selectedId.value,
  }))
);

const previews = computed(() =>
  subAgentActivityPreviews(
    props.blocks,
    props.agents.map(agent => agent.id),
    props.showReasoning
  )
);

function preview(agent: WebSessionSubAgent) {
  if (previews.value.has(agent.id)) return previews.value.get(agent.id);
  const summary = subAgentStoredSummary(agent.summary);
  if (summary) return subAgentCommandPreview(summary);
  return t(
    roster.value.activeIds.has(agent.id)
      ? 'webSession.liveSubAgentNoSummary'
      : 'webSession.subAgentNoSummary'
  );
}
function select(id: string) {
  showMenu.value = false;
  selectedId.value = id;
}
watch(
  () => props.isActive,
  value => {
    if (!value) select('');
  }
);
</script>

<template>
  <NPopover
    v-model:show="showMenu"
    trigger="click"
    placement="top-end"
    :show-arrow="false"
    :style="{ padding: '6px' }"
  >
    <template #trigger>
      <button
        ref="trigger"
        type="button"
        class="composer-sub-agent-trigger"
        :class="{ 'is-running': active > 0 }"
        :title="t('webSession.subAgentConversations') + ' · ' + counts"
        :aria-label="t('webSession.subAgentConversations') + ' · ' + counts"
        :aria-expanded="showMenu"
      >
        <NIcon size="16" aria-hidden="true"><PeopleOutline /></NIcon>
        <span>{{ active ? active + '/' : '' }}{{ agents.length }}</span>
      </button>
    </template>
    <section class="agent-list">
      <header>
        <strong>{{ t('webSession.subAgentConversations') }}</strong>
        <span>{{ counts }}</span>
      </header>
      <div class="agent-list-scroll">
        <button
          v-for="agent in roster.items"
          :key="agent.id"
          class="agent-entry"
          type="button"
          :aria-label="t('webSession.subAgentOpen', { name: agent.title })"
          @click="select(agent.id)"
        >
          <WebSessionSubAgentAvatar :thread-id="agent.id" />
          <span class="entry-body">
            <span class="entry-heading">
              <strong :title="agent.title">{{ agent.title }}</strong>
              <span class="agent-status" :class="'status-' + agent.status">{{
                t('webSession.subAgentStatus.' + agent.status)
              }}</span>
            </span>
            <span class="entry-preview">{{ preview(agent) }}</span>
          </span>
          <NIcon size="15" aria-hidden="true"><ChevronForwardOutline /></NIcon>
        </button>
      </div>
    </section>
  </NPopover>
  <NDrawer
    :show="!!selected"
    :auto-focus="false"
    width="min(680px, 100vw)"
    placement="right"
    :aria-label="t('webSession.subAgentConversations')"
    @after-enter="drawer?.focus({ preventScroll: true })"
    @after-leave="isActive && trigger?.focus({ preventScroll: true })"
    @update:show="
      value => {
        if (!value) select('');
      }
    "
  >
    <section v-if="selected" ref="drawer" class="agent-drawer" tabindex="-1">
      <header class="drawer-header">
        <WebSessionSubAgentAvatar :thread-id="selected.id" />
        <div class="entry-body">
          <div class="entry-heading">
            <NDropdown
              v-if="agents.length > 1"
              class="sub-agent-switch-menu"
              :options="options"
              trigger="click"
              placement="bottom-start"
              scrollable
              @select="select"
            >
              <button class="agent-switch" type="button" :title="t('webSession.subAgentSwitch')">
                <strong>{{ selected.title }}</strong>
                <NIcon size="15"><ChevronDownOutline /></NIcon>
              </button>
            </NDropdown>
            <strong v-else>{{ selected.title }}</strong>
            <span class="agent-status" :class="'status-' + selected.status">{{
              t('webSession.subAgentStatus.' + selected.status)
            }}</span>
          </div>
          <span class="entry-preview"
            >{{ t('webSession.subAgentConversations') }} ·
            {{ t('webSession.subAgentReadOnly') }}</span
          >
        </div>
        <button
          class="agent-close"
          type="button"
          :aria-label="t('common.close')"
          @click="select('')"
        >
          <NIcon size="21"><CloseOutline /></NIcon>
        </button>
      </header>
      <WebSessionSubAgentConversation
        :key="selected.id"
        :session-id="sessionId"
        :agent="selected"
        :blocks="blocks"
        :cwd="cwd"
        :show-reasoning="showReasoning"
        @open-tool="emit('openTool', $event)"
        @open-attachment="emit('openAttachment', $event)"
      />
    </section>
  </NDrawer>
</template>

<style scoped>
button {
  border: 0;
  background: transparent;
  padding: 0;
  color: inherit;
  text-align: left;
  font: inherit;
  cursor: pointer;
}
button:focus-visible {
  outline: 2px solid var(--app-focus-ring);
  outline-offset: -2px;
}
.composer-sub-agent-trigger {
  display: inline-flex;
  flex: none;
  align-items: center;
  border: 1px solid var(--app-border);
  border-radius: 8px;
  height: 28px;
  padding: 0 8px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--app-text-secondary);
}
.composer-sub-agent-trigger .n-icon {
  margin-right: 5px;
}
.composer-sub-agent-trigger.is-running {
  color: var(--app-working);
  background: var(--app-working-soft);
  border-color: color-mix(in srgb, var(--app-working) 25%, transparent);
}
.composer-sub-agent-trigger:hover,
.composer-sub-agent-trigger[aria-expanded='true'],
.agent-entry:hover,
.agent-close:hover {
  background: var(--app-surface-hover);
}
.agent-list {
  width: min(380px, calc(100vw - 82px));
  color: var(--app-text-primary);
}
.agent-list header,
.agent-entry,
.entry-heading,
.drawer-header,
.agent-switch,
.agent-close {
  display: flex;
  align-items: center;
  gap: 9px;
}
.agent-list header {
  justify-content: space-between;
  padding: 7px 10px 10px;
  font-size: 13px;
}
.agent-list header span,
.entry-preview {
  font-size: 12px;
  color: var(--app-text-secondary);
}
.agent-list-scroll {
  max-height: min(400px, 54dvh);
  overflow-y: auto;
  overscroll-behavior: contain;
}
.agent-entry {
  --agent-avatar-size: 33px;
  width: 100%;
  border-radius: 8px;
  padding: 9px 10px;
  font-size: 13.5px;
}
.agent-entry .n-icon {
  color: var(--app-text-muted);
}
.entry-body {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
}
.entry-heading,
.agent-switch {
  min-width: 0;
}
.entry-preview,
.entry-heading strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-status {
  flex: none;
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.agent-status::before {
  content: '';
  display: inline-block;
  background: currentColor;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  margin-right: 5px;
  vertical-align: 2px;
}
.status-running,
.status-pending_init {
  color: var(--app-working);
}
.status-completed {
  color: var(--app-success);
}
.status-errored,
.status-not_found {
  color: var(--app-error);
}
.status-interrupted {
  color: var(--app-warning);
}
.agent-drawer {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  outline: none;
  background: var(--app-surface);
  color: var(--app-text-primary);
}
:global(.sub-agent-switch-menu) {
  max-height: min(400px, 65dvh);
}
:global(.sub-agent-switch-menu .n-dropdown-option-body__label) {
  max-width: min(380px, calc(100vw - 120px));
  overflow: hidden;
  text-overflow: ellipsis;
}
.drawer-header {
  --agent-avatar-size: 38px;
  padding: max(16px, env(safe-area-inset-top)) 20px 14px;
  gap: 12px;
  font-size: 16px;
}
.agent-switch {
  gap: 4px;
}
.agent-switch:hover {
  color: var(--app-accent);
}
.agent-close {
  padding: 6px;
  border-radius: 7px;
  color: var(--app-text-secondary);
}
</style>
