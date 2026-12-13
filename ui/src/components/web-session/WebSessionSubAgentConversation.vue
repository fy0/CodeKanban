<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { NIcon, NInput } from 'naive-ui';
import {
  ArrowDownOutline,
  ChevronForwardOutline,
  SearchOutline,
  TerminalOutline,
} from '@vicons/ionicons5';
import { useLocale } from '@/composables/useLocale';
import {
  useWebSessionStore,
  type WebSessionBlock,
  type WebSessionSubAgent,
} from '@/stores/webSession';
import { renderMarkdown } from '@/utils/markdown';
import { stripMagicContextTags } from '@/utils/magicContextTags';
import { formatWebSessionTimestamp, formatWebSessionDateTime } from './webSessionTimeFormat';
import { isEmptyAssistantBlock } from './webSessionCompactTimeline';
import { resolveWebSessionConversationSearchText } from './webSessionConversationSearch';
import {
  getWebSessionInteractionKind,
  projectWebSessionInteractionTimeline,
} from './webSessionInteractionTimeline';
import WebSessionInteractionReceipt from './WebSessionInteractionReceipt.vue';
import { subAgentStoredSummary } from './webSessionSubAgentActivity';
import { createWebSessionToolPresentation } from './webSessionToolPresentation';
import { mergeSubAgentHistory, subAgentCommandPreview } from './webSessionSubAgentTimeline';

const props = defineProps<{
  sessionId: string;
  agent: WebSessionSubAgent;
  blocks: WebSessionBlock[];
  cwd?: string;
  showReasoning: boolean;
}>();
const emit = defineEmits<{
  openTool: [block: WebSessionBlock];
  openAttachment: [attachment: WebSessionBlock['attachments'][number]];
}>();
const store = useWebSessionStore();
const { t, locale } = useLocale();
const {
  getCompactToolKind,
  isCompactTool,
  compactToolLabel,
  getCompactToolDisplaySummary,
  stringifyValue,
} = createWebSessionToolPresentation({
  translate: key => t(key),
  shouldShowPending: tool => tool.status === 'running',
});
const viewport = ref<HTMLElement>();
const history = shallowRef<WebSessionBlock[]>([]);
const before = ref('');
const loading = ref(false);
const failed = ref(false);
const filter = ref('');
const pinned = ref(true);
const query = computed(() => filter.value.trim().toLowerCase());
const storedSummary = computed(() => subAgentStoredSummary(props.agent.summary));
const conversation = computed(() => {
  const all = mergeSubAgentHistory(props.agent.id, history.value, props.blocks);
  return projectWebSessionInteractionTimeline(all).filter(block => {
    if (isEmptyAssistantBlock(block)) return false;
    if (
      block.tool &&
      getCompactToolKind(block.tool) === 'reasoning' &&
      (!props.showReasoning || !block.tool.output?.trim())
    )
      return false;
    return true;
  });
});
const rows = computed(() =>
  query.value
    ? conversation.value.filter(block =>
        resolveWebSessionConversationSearchText(block).includes(query.value)
      )
    : conversation.value
);

function trackScroll() {
  const el = viewport.value;
  if (el) pinned.value = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
}
function toBottom() {
  const el = viewport.value;
  if (el) el.scrollTop = el.scrollHeight;
  pinned.value = true;
}

// The parent keys each viewer by thread. A late page cannot replace another
// agent's conversation or mutate the shared session's history cursor.
let disposed = false;
async function loadPage() {
  if (loading.value) return;
  const cursor = before.value;
  loading.value = true;
  failed.value = false;
  try {
    const page = await store.fetchHistoryWindow(props.sessionId, {
      sourceThreadId: props.agent.id,
      beforeCursor: cursor || undefined,
      limit: 80,
    });
    if (disposed) return;
    const el = viewport.value;
    const height = el?.scrollHeight ?? 0;
    const top = el?.scrollTop ?? 0;
    history.value = [...page.items, ...history.value];
    before.value = page.hasMore && page.beforeCursor !== cursor ? page.beforeCursor : '';
    loading.value = false;
    await nextTick();
    if (cursor && el) {
      el.scrollTop = top + el.scrollHeight - height;
      trackScroll();
    } else if (pinned.value && !query.value) toBottom();
  } catch {
    failed.value = true;
    loading.value = false;
  }
}
onMounted(() => {
  toBottom();
  void loadPage();
});
onBeforeUnmount(() => {
  disposed = true;
});
watch(
  query,
  value => {
    if (!value) toBottom();
    else if (viewport.value) viewport.value.scrollTop = 0;
  },
  { flush: 'post' }
);
watch(
  () => {
    const last = rows.value[rows.value.length - 1];
    return [last?.key, last?.text, last?.tool?.output, last?.tool?.status];
  },
  () => {
    if (pinned.value && !query.value && !loading.value) toBottom();
  },
  { flush: 'post' }
);

function summary(tool: NonNullable<WebSessionBlock['tool']>) {
  const value = getCompactToolDisplaySummary(tool);
  return getCompactToolKind(tool) === 'command_execution' ? subAgentCommandPreview(value) : value;
}
function markdown(text: string) {
  return renderMarkdown(stripMagicContextTags(text), {
    imageWorkingDirectory: props.cwd,
    repairMalformedOuterFence: true,
  });
}
</script>

<template>
  <div class="agent-filter">
    <NInput
      v-model:value="filter"
      clearable
      size="small"
      :placeholder="t('webSession.subAgentFilter')"
      :aria-label="t('webSession.subAgentFilter')"
    >
      <template #prefix
        ><NIcon size="15"><SearchOutline /></NIcon
      ></template>
    </NInput>
  </div>
  <div class="agent-content">
    <div ref="viewport" class="agent-history" tabindex="0" @scroll.passive="trackScroll">
      <div v-if="failed || before || loading" class="page-controls">
        <span v-if="loading">{{ t('common.loading') }}</span>
        <template v-else>
          <span v-if="failed" role="alert">{{ t('webSession.subAgentHistoryError') }}</span>
          <button type="button" @click="loadPage">
            {{ failed ? t('fileManager.retry') : t('webSession.subAgentEarlier') }}
          </button>
        </template>
      </div>
      <article
        v-if="
          !loading &&
          !conversation.length &&
          storedSummary &&
          storedSummary.toLowerCase().includes(query)
        "
      >
        <header>{{ t('webSession.subAgentSummary') }}</header>
        <div class="chat-markdown" v-html="markdown(storedSummary)"></div>
      </article>
      <div v-else-if="!loading && !failed && !rows.length" class="history-empty">
        {{ t(query ? 'webSession.subAgentNoMatch' : 'webSession.subAgentNoTimelineActivity') }}
      </div>
      <article v-for="item in rows" :key="item.key" :class="'agent-' + item.kind">
        <button
          v-if="item.tool && isCompactTool(item.tool)"
          type="button"
          class="agent-tool-row"
          :class="'state-' + item.tool.status"
          :title="getCompactToolDisplaySummary(item.tool)"
          @click="emit('openTool', item)"
        >
          <NIcon size="15"><TerminalOutline /></NIcon>
          <span class="tool-label">{{ compactToolLabel(item.tool) }}</span>
          <span v-if="(item.tool.commandGroup?.count ?? 0) > 1"
            >×{{ item.tool.commandGroup?.count }}</span
          >
          <code>{{ summary(item.tool) }}</code>
          <span v-if="item.tool.status !== 'done'">{{
            t(item.tool.status === 'error' ? 'webSession.toolError' : 'webSession.toolRunning')
          }}</span>
          <time :title="formatWebSessionDateTime(item.timestamp, locale)">{{
            formatWebSessionTimestamp(item.timestamp, locale)
          }}</time>
          <NIcon size="13"><ChevronForwardOutline /></NIcon>
        </button>
        <details v-else-if="item.tool">
          <summary>
            {{
              getCompactToolKind(item.tool) === 'reasoning'
                ? t('webSession.toolReasoning')
                : item.tool.name
            }}
            <time>{{ formatWebSessionTimestamp(item.timestamp, locale) }}</time>
          </summary>
          <pre v-if="item.tool.input">{{ stringifyValue(item.tool.input) }}</pre>
          <div
            v-if="item.tool.output"
            class="chat-markdown"
            v-html="markdown(item.tool.output)"
          ></div>
        </details>
        <template v-else>
          <header>
            <strong>{{
              item.kind === 'assistant'
                ? agent.title
                : t(item.kind === 'user' ? 'webSession.subAgentAssignment' : 'common.info')
            }}</strong>
            <time :title="formatWebSessionDateTime(item.timestamp, locale)">{{
              formatWebSessionTimestamp(item.timestamp, locale)
            }}</time>
          </header>
          <div class="agent-message">
            <WebSessionInteractionReceipt
              v-if="getWebSessionInteractionKind(item)"
              :prompt="item.detail?.prompt || item.text"
              :command="item.detail?.command"
              :questions="item.detail?.questions"
              :answers="item.detail?.answers"
            />
            <div v-else class="chat-markdown" v-html="markdown(item.text)"></div>
            <button
              v-for="file in item.attachments"
              :key="file.id"
              class="attachment"
              type="button"
              @click="emit('openAttachment', file)"
            >
              {{ file.name }}
            </button>
          </div>
        </template>
      </article>
    </div>
    <button
      v-if="!pinned"
      type="button"
      class="jump"
      :aria-label="t('webSession.jumpToBottom')"
      @click="toBottom"
    >
      <NIcon size="18"><ArrowDownOutline /></NIcon>
    </button>
  </div>
</template>

<style scoped>
.agent-filter {
  padding: 0 20px 14px;
  border-bottom: 1px solid var(--app-border);
}
.agent-content {
  flex: 1;
  min-height: 0;
  position: relative;
}
.agent-history {
  height: 100%;
  box-sizing: border-box;
  overflow-y: auto;
  overflow-anchor: none;
  overscroll-behavior: contain;
  padding: 18px 20px max(24px, env(safe-area-inset-bottom));
  font-size: 13.5px;
  line-height: 1.7;
}
.agent-history:focus-visible {
  outline: 1px solid var(--app-focus-ring);
  outline-offset: -2px;
}
button {
  font: inherit;
  color: var(--app-accent);
  background: transparent;
  border: none;
  cursor: pointer;
}
.page-controls,
.history-empty {
  color: var(--app-text-muted);
  text-align: center;
  font-size: 13px;
  margin-bottom: 14px;
}
.history-empty {
  padding-top: 25%;
}
article + article {
  margin-top: 18px;
}
article header {
  display: flex;
  gap: 9px;
  align-items: baseline;
  font-size: 12px;
  color: var(--app-text-secondary);
  margin-bottom: 5px;
  overflow-wrap: anywhere;
}
time {
  flex: none;
  font-size: 11px;
  color: var(--app-text-muted);
  font-variant-numeric: tabular-nums;
}
.agent-user header {
  justify-content: flex-end;
}
.agent-user .agent-message {
  padding: 10px 14px;
  margin-left: auto;
  max-width: 92%;
  width: fit-content;
  background: var(--app-accent-soft);
  border-radius: 12px 4px 12px 12px;
}
.agent-message {
  min-width: 0;
  overflow-wrap: anywhere;
}
.agent-system {
  color: var(--app-text-secondary);
}
.agent-tool + .agent-tool {
  margin-top: 2px;
}
.agent-tool-row,
details {
  width: 100%;
  box-sizing: border-box;
  padding: 7px 8px;
  border-radius: 7px;
  font-size: 12px;
  color: var(--app-text-secondary);
  background: color-mix(in srgb, var(--app-surface-sunken) 52%, transparent);
}
.agent-tool-row {
  display: flex;
  gap: 7px;
  align-items: center;
  text-align: left;
  white-space: nowrap;
}
.agent-tool-row:hover,
summary:hover {
  background: var(--app-surface-hover);
}
.agent-tool-row .n-icon {
  flex: none;
}
.agent-tool-row code,
.tool-label {
  overflow: hidden;
  text-overflow: ellipsis;
}
.tool-label {
  max-width: 32%;
  color: var(--app-text-primary);
}
.agent-tool-row code {
  flex: 1;
  min-width: 0;
}
.state-error .tool-label,
.state-error {
  color: var(--app-error);
}
.state-running .tool-label,
.state-running {
  color: var(--app-working);
}
summary {
  cursor: pointer;
  overflow-wrap: anywhere;
}
summary time {
  margin-left: 8px;
}
details pre {
  overflow: auto;
  max-height: 360px;
}
.attachment {
  overflow-wrap: anywhere;
}
.jump {
  position: absolute;
  bottom: 16px;
  right: 24px;
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: var(--app-surface-raised);
  border: 1px solid var(--app-border);
  box-shadow: 0 2px 10px var(--app-shadow-subtle);
}
@media (max-width: 540px) {
  .agent-history {
    padding-inline: 14px;
  }
  .agent-tool-row time {
    display: none;
  }
}
</style>
