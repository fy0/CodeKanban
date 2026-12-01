<template>
  <div class="code-viewer" :class="{ 'is-wrap': wordWrap, 'is-editing': editing }">
    <div v-if="editing" class="code-editor-shell">
      <textarea
        ref="textareaRef"
        :value="draftContent"
        class="code-editor-textarea"
        spellcheck="false"
        autocomplete="off"
        autocapitalize="off"
        @input="handleInput"
        @keydown="handleEditorKeydown"
      ></textarea>
    </div>
    <div v-else class="code-lines-scroll">
      <div class="code-lines-table">
        <div v-for="(html, idx) in highlightedLines" :key="idx" class="code-line-row">
          <span class="code-line-number">{{ idx + 1 }}</span>
          <code class="code-line-text hljs" v-html="html || '&nbsp;'"></code>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import { highlightCodeLines } from '@/utils/markdown';
import { resolveHighlightLanguageForPath } from '@/components/files/fileIconResolver';

const props = withDefaults(
  defineProps<{
    content: string;
    filePath?: string;
    wordWrap?: boolean;
    editing?: boolean;
    draftContent?: string;
  }>(),
  {
    filePath: '',
    wordWrap: false,
    editing: false,
    draftContent: '',
  }
);

const emit = defineEmits<{
  'update:draftContent': [value: string];
  save: [];
  cancel: [];
}>();

const textareaRef = ref<HTMLTextAreaElement | null>(null);
const language = computed(() => resolveHighlightLanguageForPath(props.filePath));
const highlightedLines = computed(() => highlightCodeLines(props.content, language.value));

watch(
  () => props.editing,
  async active => {
    if (!active) return;
    await nextTick();
    textareaRef.value?.focus();
  }
);

function handleInput(event: Event) {
  emit('update:draftContent', (event.target as HTMLTextAreaElement).value);
}

function handleEditorKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
    event.preventDefault();
    emit('save');
    return;
  }
  if (event.key === 'Escape') {
    event.preventDefault();
    emit('cancel');
    return;
  }
  if (event.key === 'Tab') {
    const el = textareaRef.value;
    if (!el) return;
    event.preventDefault();
    const start = el.selectionStart;
    const end = el.selectionEnd;
    const next = `${el.value.slice(0, start)}  ${el.value.slice(end)}`;
    emit('update:draftContent', next);
    void nextTick(() => {
      el.selectionStart = el.selectionEnd = start + 2;
    });
  }
}
</script>

<style scoped>
.code-viewer {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', monospace;
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--app-text-primary);
}

.code-lines-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 8px 0 16px;
  scrollbar-width: thin;
}

.code-lines-table {
  min-width: 100%;
  width: max-content;
}

.code-viewer.is-wrap .code-lines-table {
  width: 100%;
}

.code-line-row {
  display: grid;
  grid-template-columns: 52px minmax(0, 1fr);
  min-height: 20px;
}

.code-line-row:hover {
  background: color-mix(in srgb, var(--app-surface-hover) 65%, transparent);
}

.code-line-number {
  padding: 0 12px 0 8px;
  text-align: right;
  color: var(--app-text-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  user-select: none;
  opacity: 0.72;
}

.code-line-text {
  display: block;
  padding: 0 16px 0 6px;
  background: transparent !important;
  color: inherit;
  white-space: pre;
  tab-size: 4;
  min-width: 0;
}

.code-viewer.is-wrap .code-line-text {
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
}

.code-editor-shell {
  display: flex;
  flex: 1;
  min-height: 0;
}

.code-editor-textarea {
  flex: 1;
  width: 100%;
  min-height: 280px;
  padding: 12px 16px;
  border: none;
  outline: none;
  resize: none;
  background: var(--app-surface);
  color: var(--app-text-primary);
  font-family: inherit;
  font-size: 12.5px;
  line-height: 1.6;
  tab-size: 4;
  white-space: pre;
  overflow: auto;
}

.code-viewer.is-wrap .code-editor-textarea {
  white-space: pre-wrap;
  word-break: break-word;
}

@media (max-width: 820px) {
  .code-line-row {
    grid-template-columns: 40px minmax(0, 1fr);
  }

  .code-line-number {
    padding: 0 8px 0 4px;
    font-size: 10px;
  }

  .code-line-text {
    padding: 0 10px 0 4px;
  }
}
</style>
