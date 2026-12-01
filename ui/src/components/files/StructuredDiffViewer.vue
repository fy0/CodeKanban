<template>
  <div class="structured-diff" :class="{ 'is-wrap': wordWrap, 'is-split': effectiveView === 'split' }">
    <div v-if="parsed.isBinary" class="structured-diff-state">
      {{ binaryHint }}
    </div>
    <div v-else-if="parsed.hunks.length === 0" class="structured-diff-state">
      {{ emptyHint }}
    </div>
    <div v-else class="structured-diff-hunks">
      <section v-for="hunk in parsed.hunks" :key="hunk.id" class="diff-hunk">
        <button
          type="button"
          class="diff-hunk-header"
          :aria-expanded="!collapsedHunks.has(hunk.id)"
          @click="toggleHunk(hunk.id)"
        >
          <span class="diff-hunk-chevron">{{ collapsedHunks.has(hunk.id) ? '▸' : '▾' }}</span>
          <span class="diff-hunk-range">{{ formatHunkRange(hunk) }}</span>
          <span v-if="hunk.contextHeading" class="diff-hunk-context">{{ hunk.contextHeading }}</span>
        </button>

        <div v-if="!collapsedHunks.has(hunk.id)" class="diff-hunk-body">
          <!-- Unified view -->
          <div v-if="effectiveView === 'unified'" class="diff-table diff-table--unified">
            <div
              v-for="(line, lineIdx) in hunk.lines"
              :key="`${hunk.id}:u:${lineIdx}`"
              class="diff-row"
              :class="`is-${line.type}`"
            >
              <span class="diff-gutter diff-gutter--old">{{ line.oldLine ?? '' }}</span>
              <span class="diff-gutter diff-gutter--new">{{ line.newLine ?? '' }}</span>
              <span class="diff-sign" aria-hidden="true">{{ signFor(line.type) }}</span>
              <code
                class="diff-code hljs"
                v-html="line.highlightedHtml || '&nbsp;'"
              ></code>
            </div>
          </div>

          <!-- Side-by-side split view -->
          <div v-else class="diff-table diff-table--split">
            <div v-for="row in hunk.splitRows" :key="row.key" class="diff-split-row">
              <div
                class="diff-split-cell diff-split-cell--left"
                :class="row.left ? `is-${row.left.type}` : 'is-empty'"
              >
                <span class="diff-gutter">{{ row.left?.oldLine ?? '' }}</span>
                <span class="diff-sign" aria-hidden="true">{{
                  row.left ? signFor(row.left.type) : ''
                }}</span>
                <code
                  class="diff-code hljs"
                  v-html="row.left ? row.left.highlightedHtml || '&nbsp;' : '&nbsp;'"
                ></code>
              </div>
              <div
                class="diff-split-cell diff-split-cell--right"
                :class="row.right ? `is-${row.right.type}` : 'is-empty'"
              >
                <span class="diff-gutter">{{ row.right?.newLine ?? '' }}</span>
                <span class="diff-sign" aria-hidden="true">{{
                  row.right ? signFor(row.right.type) : ''
                }}</span>
                <code
                  class="diff-code hljs"
                  v-html="row.right ? row.right.highlightedHtml || '&nbsp;' : '&nbsp;'"
                ></code>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import {
  buildUntrackedParsedDiff,
  parseUnifiedDiff,
  type DiffLineType,
  type ParsedDiffHunk,
} from '@/components/files/unifiedDiffParser';
import { resolveHighlightLanguageForPath } from '@/components/files/fileIconResolver';

const props = withDefaults(
  defineProps<{
    diffText?: string;
    untrackedText?: string;
    filePath?: string;
    viewMode?: 'unified' | 'split';
    wordWrap?: boolean;
    compact?: boolean;
    binaryHint?: string;
    emptyHint?: string;
  }>(),
  {
    diffText: '',
    untrackedText: '',
    filePath: '',
    viewMode: 'unified',
    wordWrap: false,
    compact: false,
    binaryHint: 'Binary file changed',
    emptyHint: 'No diff changes',
  }
);

const collapsedHunks = ref<Set<string>>(new Set());

const language = computed(() => resolveHighlightLanguageForPath(props.filePath));
const effectiveView = computed<'unified' | 'split'>(() =>
  props.compact ? 'unified' : props.viewMode
);

const parsed = computed(() => {
  if (props.diffText) {
    return parseUnifiedDiff(props.diffText, language.value);
  }
  if (props.untrackedText !== '') {
    return buildUntrackedParsedDiff(props.untrackedText, language.value);
  }
  return { hunks: [], additions: 0, deletions: 0, isBinary: false };
});

watch(
  () => [props.filePath, props.diffText, props.untrackedText],
  () => {
    collapsedHunks.value = new Set();
  }
);

function toggleHunk(id: string) {
  const next = new Set(collapsedHunks.value);
  if (next.has(id)) {
    next.delete(id);
  } else {
    next.add(id);
  }
  collapsedHunks.value = next;
}

function formatHunkRange(hunk: ParsedDiffHunk): string {
  return `@@ -${hunk.oldStart},${hunk.oldCount} +${hunk.newStart},${hunk.newCount} @@`;
}

function signFor(type: DiffLineType): string {
  if (type === 'add') return '+';
  if (type === 'del') return '-';
  return '';
}
</script>

<style scoped>
.structured-diff {
  --diff-add-bg: color-mix(in srgb, var(--app-change-addition, #16a34a) 13%, transparent);
  --diff-add-gutter: color-mix(in srgb, var(--app-change-addition, #16a34a) 22%, transparent);
  --diff-add-mark: color-mix(in srgb, var(--app-change-addition, #16a34a) 32%, transparent);
  --diff-del-bg: color-mix(in srgb, var(--app-change-deletion, #dc2626) 12%, transparent);
  --diff-del-gutter: color-mix(in srgb, var(--app-change-deletion, #dc2626) 22%, transparent);
  --diff-del-mark: color-mix(in srgb, var(--app-change-deletion, #dc2626) 32%, transparent);
  --diff-hunk-bg: color-mix(in srgb, var(--app-info, #0284c7) 8%, var(--app-surface-sunken));
  --diff-empty-bg: color-mix(in srgb, var(--app-surface-sunken) 65%, transparent);

  width: 100%;
  min-width: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', monospace;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--app-text-primary);
}

.structured-diff-state {
  padding: 28px 16px;
  text-align: center;
  color: var(--app-text-secondary);
  font-family: inherit;
  font-size: 13px;
}

.structured-diff-hunks {
  display: flex;
  flex-direction: column;
}

.diff-hunk + .diff-hunk {
  border-top: 1px solid var(--app-border);
}

.diff-hunk-header {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 5px 12px;
  border: none;
  border-bottom: 1px solid color-mix(in srgb, var(--app-border) 70%, transparent);
  background: var(--diff-hunk-bg);
  color: var(--app-text-secondary);
  font-family: inherit;
  font-size: 11.5px;
  text-align: left;
  cursor: pointer;
  user-select: none;
}

.diff-hunk-header:hover {
  background: color-mix(in srgb, var(--app-info, #0284c7) 13%, var(--app-surface-sunken));
}

.diff-hunk-chevron {
  width: 12px;
  flex: 0 0 12px;
  color: var(--app-text-muted);
}

.diff-hunk-range {
  color: var(--app-info, #0284c7);
  font-weight: 600;
  flex-shrink: 0;
}

.diff-hunk-context {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--app-text-muted);
}

.diff-hunk-body {
  width: 100%;
  overflow-x: auto;
  scrollbar-width: thin;
}

.diff-table {
  min-width: 100%;
  width: max-content;
}

.structured-diff.is-wrap .diff-table {
  width: 100%;
}

.diff-row {
  display: grid;
  grid-template-columns: 44px 44px 18px minmax(0, 1fr);
  align-items: stretch;
  min-height: 20px;
}

.diff-row.is-add {
  background: var(--diff-add-bg);
}

.diff-row.is-del {
  background: var(--diff-del-bg);
}

.diff-row.is-meta {
  background: var(--app-surface-sunken);
  color: var(--app-text-muted);
}

.diff-gutter {
  padding: 0 8px 0 4px;
  text-align: right;
  color: var(--app-text-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  user-select: none;
  border-right: 1px solid color-mix(in srgb, var(--app-border) 55%, transparent);
  background: color-mix(in srgb, var(--app-surface) 92%, var(--app-surface-sunken) 8%);
}

.diff-row.is-add .diff-gutter,
.diff-split-cell.is-add .diff-gutter {
  background: var(--diff-add-gutter);
  color: var(--app-change-addition, #15803d);
}

.diff-row.is-del .diff-gutter,
.diff-split-cell.is-del .diff-gutter {
  background: var(--diff-del-gutter);
  color: var(--app-change-deletion, #dc2626);
}

.diff-sign {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  user-select: none;
}

.diff-row.is-add .diff-sign,
.diff-split-cell.is-add .diff-sign {
  color: var(--app-change-addition, #15803d);
}

.diff-row.is-del .diff-sign,
.diff-split-cell.is-del .diff-sign {
  color: var(--app-change-deletion, #dc2626);
}

.diff-code {
  display: block;
  padding: 0 12px 0 4px;
  margin: 0;
  background: transparent !important;
  color: inherit;
  white-space: pre;
  tab-size: 4;
  min-width: 0;
}

.structured-diff.is-wrap .diff-code {
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
}

.diff-row.is-add :deep(.diff-inline-mark),
.diff-split-cell.is-add :deep(.diff-inline-mark) {
  background: var(--diff-add-mark);
  color: inherit;
  border-radius: 2px;
  padding: 0 1px;
}

.diff-row.is-del :deep(.diff-inline-mark),
.diff-split-cell.is-del :deep(.diff-inline-mark) {
  background: var(--diff-del-mark);
  color: inherit;
  border-radius: 2px;
  padding: 0 1px;
}

/* Split (side-by-side) layout */
.diff-table--split {
  width: 100%;
  min-width: 680px;
}

.structured-diff.is-wrap .diff-table--split {
  min-width: 0;
}

.diff-split-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  min-height: 20px;
}

.diff-split-cell {
  display: grid;
  grid-template-columns: 44px 18px minmax(0, 1fr);
  align-items: stretch;
  min-width: 0;
  overflow: hidden;
}

.diff-split-cell--left {
  border-right: 1px solid var(--app-border);
}

.diff-split-cell.is-add {
  background: var(--diff-add-bg);
}

.diff-split-cell.is-del {
  background: var(--diff-del-bg);
}

.diff-split-cell.is-empty {
  background: var(--diff-empty-bg);
}

.diff-split-cell .diff-code {
  overflow-x: auto;
  scrollbar-width: none;
}

@media (max-width: 820px) {
  .structured-diff {
    font-size: 12px;
  }

  .diff-row {
    grid-template-columns: 34px 34px 14px minmax(0, 1fr);
  }

  .diff-gutter {
    padding: 0 4px 0 2px;
    font-size: 10px;
  }

  .diff-code {
    padding: 0 8px 0 2px;
  }
}
</style>
