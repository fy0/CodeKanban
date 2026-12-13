<template>
  <div class="file-preview-shell" :class="{ 'is-mobile': mobile }">
    <header v-if="showHeader" class="file-preview-header">
      <div class="file-preview-left">
        <button
          v-if="showBackButton"
          type="button"
          class="preview-icon-btn preview-back-btn"
          :title="backLabel"
          :aria-label="backLabel"
          @click="emit('close')"
        >
          <n-icon :size="16"><ArrowBackOutline /></n-icon>
        </button>

        <FileEntryIcon
          v-if="effectivePath"
          :path="effectivePath"
          :preview-kind="previewResult?.previewKind"
          :size="15"
        />

        <div class="file-preview-path-wrap">
          <div v-if="pathSegments.length > 0" class="file-preview-breadcrumbs" :title="effectivePath">
            <template v-for="(seg, idx) in pathSegments" :key="seg.path">
              <span v-if="idx > 0" class="file-preview-sep">/</span>
              <button
                v-if="idx < pathSegments.length - 1 && canRevealDirectory"
                type="button"
                class="file-preview-crumb is-dir"
                @click="emit('reveal-directory', seg.path)"
              >
                {{ seg.name }}
              </button>
              <span
                v-else
                class="file-preview-crumb"
                :class="idx === pathSegments.length - 1 ? 'is-leaf' : 'is-dir-static'"
              >
                {{ seg.name }}
              </span>
            </template>
          </div>
          <span v-else-if="headerTitle" class="file-preview-title">{{ headerTitle }}</span>

          <span
            v-if="statusLetter"
            class="preview-status-badge"
            :class="`status-${statusKind || 'modified'}`"
            :title="statusTitle"
          >
            {{ statusLetter }}
          </span>
          <span v-if="showDiffStats" class="preview-diff-stats">
            <span v-if="diffAdditions > 0" class="stat-add">+{{ diffAdditions }}</span>
            <span v-if="diffDeletions > 0" class="stat-del">-{{ diffDeletions }}</span>
          </span>
          <span v-if="isDirty" class="preview-dirty-dot" :title="t('fileManager.unsavedChanges')"></span>
        </div>
      </div>

      <div class="file-preview-controls">
        <!-- Prev / Next change navigation -->
        <div v-if="showNavigation" class="preview-btn-group">
          <n-tooltip placement="bottom" :delay="300">
            <template #trigger>
              <button
                type="button"
                class="preview-icon-btn"
                :disabled="!canNavigatePrev"
                :aria-label="t('gitChanges.previousFile')"
                @click="emit('navigate-prev')"
              >
                <n-icon :size="14"><ChevronUpOutline /></n-icon>
              </button>
            </template>
            {{ t('gitChanges.previousFile') }}
          </n-tooltip>
          <n-tooltip placement="bottom" :delay="300">
            <template #trigger>
              <button
                type="button"
                class="preview-icon-btn"
                :disabled="!canNavigateNext"
                :aria-label="t('gitChanges.nextFile')"
                @click="emit('navigate-next')"
              >
                <n-icon :size="14"><ChevronDownOutline /></n-icon>
              </button>
            </template>
            {{ t('gitChanges.nextFile') }}
          </n-tooltip>
        </div>

        <!-- Unified / Split toggle in Diff mode (desktop only) -->
        <div
          v-if="previewMode === 'diff' && canShowStructuredDiff && !mobile"
          class="preview-segmented"
        >
          <button
            type="button"
            class="preview-seg-btn"
            :class="{ 'is-active': diffViewStyle === 'unified' }"
            :title="t('gitChanges.unifiedDiff')"
            @click="setDiffViewStyle('unified')"
          >
            {{ t('gitChanges.unifiedDiffShort') }}
          </button>
          <button
            type="button"
            class="preview-seg-btn"
            :class="{ 'is-active': diffViewStyle === 'split' }"
            :title="t('gitChanges.splitDiff')"
            @click="setDiffViewStyle('split')"
          >
            {{ t('gitChanges.splitDiffShort') }}
          </button>
        </div>

        <!-- Diff / File mode switch -->
        <div v-if="showDiffToggle" class="preview-segmented" role="tablist">
          <button
            type="button"
            class="preview-seg-btn"
            :class="{ 'is-active': previewMode === 'diff' }"
            @click="emit('mode-change', 'diff')"
          >
            {{ diffLabel }}
          </button>
          <button
            type="button"
            class="preview-seg-btn"
            :class="{ 'is-active': previewMode === 'file' }"
            @click="emit('mode-change', 'file')"
          >
            {{ fileLabel }}
          </button>
        </div>

        <!-- Rendered page / source toggle -->
        <div
          v-if="previewMode === 'file' && (isMarkdownPreview || isHtmlPreview) && !editing"
          class="preview-segmented"
        >
          <button
            type="button"
            class="preview-seg-btn"
            :class="{ 'is-active': showRendered }"
            :aria-pressed="showRendered"
            @click="contentView = 'rendered'"
          >
            {{ t('fileManager.markdownRendered') }}
          </button>
          <button
            type="button"
            class="preview-seg-btn"
            :class="{ 'is-active': !showRendered }"
            :aria-pressed="!showRendered"
            @click="contentView = 'source'"
          >
            {{ t('fileManager.markdownSource') }}
          </button>
        </div>

        <!-- Word wrap toggle -->
        <n-tooltip v-if="showCodeControls" placement="bottom" :delay="300">
          <template #trigger>
            <button
              type="button"
              class="preview-icon-btn"
              :class="{ 'is-active': wordWrap }"
              :aria-pressed="wordWrap"
              :aria-label="t('fileManager.toggleWrap')"
              @click="wordWrap = !wordWrap"
            >
              <n-icon :size="15"><ReturnDownBackOutline /></n-icon>
            </button>
          </template>
          {{ t('fileManager.toggleWrap') }}
        </n-tooltip>

        <!-- Edit / Save / Cancel for editable text files -->
        <template v-if="canEdit && previewMode === 'file' && isEditableText && !previewResult?.truncated">
          <template v-if="editing">
            <n-button size="tiny" quaternary :disabled="saving" @click="cancelEditing">
              {{ t('common.cancel') }}
            </n-button>
            <n-button
              size="tiny"
              type="primary"
              :loading="saving"
              :disabled="!isDirty"
              @click="saveEditing"
            >
              {{ t('common.save') }}
            </n-button>
          </template>
          <n-tooltip v-else placement="bottom" :delay="300">
            <template #trigger>
              <button
                type="button"
                class="preview-icon-btn"
                :aria-label="t('common.edit')"
                @click="startEditing"
              >
                <n-icon :size="15"><CreateOutline /></n-icon>
              </button>
            </template>
            {{ t('common.edit') }}
          </n-tooltip>
        </template>

        <!-- Open in Files tab (used by Changes view) -->
        <n-tooltip v-if="showOpenInFiles && effectivePath" placement="bottom" :delay="300">
          <template #trigger>
            <button
              type="button"
              class="preview-icon-btn"
              :aria-label="t('gitChanges.openInFiles')"
              @click="emit('open-in-files', effectivePath)"
            >
              <n-icon :size="15"><FolderOpenOutline /></n-icon>
            </button>
          </template>
          {{ t('gitChanges.openInFiles') }}
        </n-tooltip>

        <!-- Copy path -->
        <n-tooltip v-if="effectivePath" placement="bottom" :delay="300">
          <template #trigger>
            <button
              type="button"
              class="preview-icon-btn"
              :aria-label="t('fileManager.copyPath')"
              @click="copyPath"
            >
              <n-icon :size="15">
                <CheckmarkOutline v-if="copiedTarget === 'path'" />
                <CopyOutline v-else />
              </n-icon>
            </button>
          </template>
          {{ copiedTarget === 'path' ? t('common.copied') : t('fileManager.copyPath') }}
        </n-tooltip>

        <!-- Copy content (for text/diff) -->
        <n-tooltip v-if="copyableContent !== null && !mobile" placement="bottom" :delay="300">
          <template #trigger>
            <button
              type="button"
              class="preview-icon-btn"
              :aria-label="t('fileManager.copyContent')"
              @click="copyContent"
            >
              <n-icon :size="15">
                <CheckmarkOutline v-if="copiedTarget === 'content'" />
                <DocumentTextOutline v-else />
              </n-icon>
            </button>
          </template>
          {{ copiedTarget === 'content' ? t('common.copied') : t('fileManager.copyContent') }}
        </n-tooltip>

        <!-- Download -->
        <n-tooltip v-if="previewResult" placement="bottom" :delay="300">
          <template #trigger>
            <button
              type="button"
              class="preview-icon-btn"
              :aria-label="downloadLabel"
              @click="emit('download')"
            >
              <n-icon :size="15"><DownloadOutline /></n-icon>
            </button>
          </template>
          {{ downloadLabel }}
        </n-tooltip>
      </div>
    </header>

    <!-- Body -->
    <div v-if="previewMode === 'diff' && diffLoading" class="file-preview-empty">
      <n-spin size="small" />
    </div>
    <div v-else-if="previewMode === 'diff' && diffError" class="file-preview-empty">
      <n-alert type="error" :show-icon="false">{{ diffError }}</n-alert>
    </div>
    <template v-else-if="previewMode === 'diff'">
      <div v-if="canShowStructuredDiff" class="file-preview-body is-flush">
        <StructuredDiffViewer
          :diff-text="diffResult?.available ? diffResult.diffText || '' : ''"
          :untracked-text="untrackedDiffText"
          :file-path="effectivePath"
          :view-mode="diffViewStyle"
          :word-wrap="wordWrap"
          :compact="mobile"
          :binary-hint="binaryPreviewHint"
          :empty-hint="diffUnavailableText"
        />
      </div>
      <div v-else class="file-preview-empty">
        <div class="preview-empty-card">
          <p class="preview-empty-text">{{ diffUnavailableText }}</p>
          <n-button
            v-if="previewResult"
            size="small"
            secondary
            @click="emit('mode-change', 'file')"
          >
            {{ fileLabel }}
          </n-button>
        </div>
      </div>
    </template>

    <div v-else-if="previewLoading" class="file-preview-empty">
      <n-spin size="small" />
    </div>
    <div v-else-if="previewError" class="file-preview-empty">
      <n-alert type="error" :show-icon="false">{{ previewError }}</n-alert>
    </div>
    <template v-else-if="previewResult">
      <div
        class="file-preview-body"
        :class="{
          'is-flush': showCodeViewer || showHtmlFrame,
          'is-media': previewResult.previewKind === 'image' || previewResult.previewKind === 'pdf',
        }"
      >
        <div v-if="previewResult.previewKind === 'image'" class="file-preview-image-stage">
          <img
            :src="previewResult.inlineUrl"
            :alt="previewResult.entry.name"
            class="file-preview-image"
            @click="emit('image-preview')"
          />
        </div>
        <iframe
          v-else-if="showHtmlFrame"
          :src="previewResult.inlineUrl"
          :title="previewResult.entry.name"
          class="file-preview-html"
          sandbox="allow-scripts"
          referrerpolicy="no-referrer"
        ></iframe>
        <div
          v-else-if="isMarkdownPreview && showRendered"
          class="file-preview-markdown chat-markdown"
          @click.capture="handleMarkdownClick"
          v-html="renderedMarkdown"
        ></div>
        <CodeContentViewer
          v-else-if="showCodeViewer"
          :content="effectiveTextContent"
          :file-path="effectivePath"
          :word-wrap="wordWrap"
          :editing="editing"
          :draft-content="draftContent"
          @update:draft-content="draftContent = $event"
          @save="saveEditing"
          @cancel="cancelEditing"
        />
        <iframe
          v-else-if="previewResult.previewKind === 'pdf'"
          :src="previewResult.inlineUrl"
          class="file-preview-frame"
          :title="previewResult.entry.name"
        ></iframe>
        <audio
          v-else-if="previewResult.previewKind === 'audio'"
          :src="previewResult.inlineUrl"
          controls
          class="file-preview-media"
        ></audio>
        <video
          v-else-if="previewResult.previewKind === 'video'"
          :src="previewResult.inlineUrl"
          controls
          class="file-preview-media"
        ></video>
        <div v-else class="file-preview-binary">
          <p>{{ binaryPreviewHint }}</p>
          <n-button size="small" secondary @click="emit('download')">
            {{ downloadLabel }}
          </n-button>
        </div>
      </div>

      <div v-if="previewResult.truncated && !showHtmlFrame" class="file-preview-truncated">
        {{ previewTruncatedLabel }}
      </div>
    </template>
    <div v-else class="file-preview-empty">
      <div class="preview-empty-card">
        <n-icon :size="28" class="preview-empty-icon"><DocumentTextOutline /></n-icon>
        <p class="preview-empty-text">{{ emptyLabel }}</p>
      </div>
    </div>

    <!-- Slim IDE footer bar -->
    <footer v-if="showFooter" class="file-preview-footer">
      <span class="file-preview-footer-meta">{{ footerMeta }}</span>
      <span v-if="footerRightText" class="file-preview-footer-right">{{ footerRightText }}</span>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useStorage } from '@vueuse/core';
import {
  ArrowBackOutline,
  CheckmarkOutline,
  ChevronDownOutline,
  ChevronUpOutline,
  CopyOutline,
  CreateOutline,
  DocumentTextOutline,
  DownloadOutline,
  FolderOpenOutline,
  ReturnDownBackOutline,
} from '@vicons/ionicons5';
import { useI18n } from 'vue-i18n';
import FileEntryIcon from '@/components/files/FileEntryIcon.vue';
import CodeContentViewer from '@/components/files/CodeContentViewer.vue';
import StructuredDiffViewer from '@/components/files/StructuredDiffViewer.vue';
import { isHtmlFile, resolveFileVisualMeta } from '@/components/files/fileIconResolver';
import type { FilePreviewMode } from '@/components/files/fileManagerDiff';
import type {
  FileManagerDiffResult,
  FileManagerGitStatusKind,
  FileManagerPreviewResult,
} from '@/types/fileManager';

const props = withDefaults(
  defineProps<{
    previewResult: FileManagerPreviewResult | null;
    previewLoading: boolean;
    previewError: string;
    previewFallbackText: string;
    renderedMarkdown: string;
    previewMeta: string;
    emptyLabel: string;
    binaryPreviewHint: string;
    previewTruncatedLabel: string;
    downloadLabel: string;
    previewMode: FilePreviewMode;
    showDiffToggle: boolean;
    fileLabel: string;
    diffLabel: string;
    diffResult: FileManagerDiffResult | null;
    diffLoading: boolean;
    diffError: string;
    renderedDiff?: string;
    diffUnavailableText: string;
    backLabel?: string;
    fallbackTitle?: string;
    filePath?: string;
    statusKind?: FileManagerGitStatusKind;
    statusLetter?: string;
    statusTitle?: string;
    diffAdditions?: number;
    diffDeletions?: number;
    diffStatsAvailable?: boolean;
    mobile?: boolean;
    showBackButton?: boolean;
    canEdit?: boolean;
    saving?: boolean;
    canRevealDirectory?: boolean;
    showOpenInFiles?: boolean;
    showNavigation?: boolean;
    canNavigatePrev?: boolean;
    canNavigateNext?: boolean;
  }>(),
  {
    renderedDiff: '',
    backLabel: '',
    fallbackTitle: '',
    filePath: '',
    statusKind: undefined,
    statusLetter: '',
    statusTitle: '',
    diffAdditions: 0,
    diffDeletions: 0,
    diffStatsAvailable: false,
    mobile: false,
    showBackButton: false,
    canEdit: false,
    saving: false,
    canRevealDirectory: false,
    showOpenInFiles: false,
    showNavigation: false,
    canNavigatePrev: false,
    canNavigateNext: false,
  }
);

const emit = defineEmits<{
  (e: 'close'): void;
  (e: 'download'): void;
  (e: 'image-preview'): void;
  (e: 'open-linked-file', path: string): void;
  (e: 'mode-change', value: FilePreviewMode): void;
  (e: 'save-content', content: string): void;
  (e: 'reveal-directory', path: string): void;
  (e: 'open-in-files', path: string): void;
  (e: 'navigate-prev'): void;
  (e: 'navigate-next'): void;
}>();

const FALLBACK_LABELS: Record<string, string> = {
  'common.cancel': 'Cancel',
  'common.save': 'Save',
  'common.edit': 'Edit',
  'common.copied': 'Copied',
  'fileManager.unsavedChanges': 'Unsaved changes',
  'fileManager.markdownRendered': 'Preview',
  'fileManager.markdownSource': 'Source',
  'fileManager.toggleWrap': 'Word Wrap',
  'fileManager.copyPath': 'Copy Path',
  'fileManager.copyContent': 'Copy Content',
  'fileManager.lineCount': '{count} lines',
  'gitChanges.previousFile': 'Previous changed file',
  'gitChanges.nextFile': 'Next changed file',
  'gitChanges.unifiedDiff': 'Unified diff',
  'gitChanges.splitDiff': 'Split diff',
  'gitChanges.unifiedDiffShort': 'Unified',
  'gitChanges.splitDiffShort': 'Split',
  'gitChanges.openInFiles': 'Open in Files',
};

let i18nTranslate: ((key: string, params?: Record<string, unknown>) => string) | null = null;
try {
  const { t: rawT } = useI18n();
  i18nTranslate = (key, params) => (params ? rawT(key, params) : rawT(key));
} catch {
  i18nTranslate = null;
}

function t(key: string, params?: Record<string, unknown>): string {
  if (i18nTranslate) {
    return i18nTranslate(key, params);
  }
  const template = FALLBACK_LABELS[key] ?? key;
  if (!params) return template;
  return template.replace(/\{(\w+)\}/g, (_, name: string) => String(params[name] ?? ''));
}
const diffViewStyle = useStorage<'unified' | 'split'>('codekanban-diff-view-style', 'unified');
const wordWrap = useStorage<boolean>('codekanban-preview-word-wrap', false);
const contentView = ref<'rendered' | 'source'>();
const editing = ref(false);
const draftContent = ref('');
const copiedTarget = ref<'' | 'path' | 'content'>('');
let copyTimer: ReturnType<typeof setTimeout> | null = null;

const effectivePath = computed(
  () => props.filePath || props.previewResult?.entry.path || props.diffResult?.path || ''
);

const pathSegments = computed(() => {
  const parts = effectivePath.value.split('/').filter(Boolean);
  let acc = '';
  return parts.map(name => {
    acc = acc ? `${acc}/${name}` : name;
    return { name, path: acc };
  });
});

const headerTitle = computed(() => props.previewResult?.entry.name || props.fallbackTitle);
const showHeader = computed(
  () =>
    props.showBackButton ||
    Boolean(props.previewResult) ||
    props.showDiffToggle ||
    Boolean(props.fallbackTitle) ||
    Boolean(effectivePath.value)
);

const isMarkdownPreview = computed(() => props.previewResult?.previewKind === 'markdown');
const isHtmlPreview = computed(
  () => props.previewResult?.previewKind === 'text' && isHtmlFile(props.previewResult.entry.name)
);
// HTML can run scripts, so render it only after an explicit click.
const showRendered = computed(
  () =>
    !editing.value &&
    (contentView.value ? contentView.value === 'rendered' : isMarkdownPreview.value)
);
const showHtmlFrame = computed(() => isHtmlPreview.value && showRendered.value);
const isEditableText = computed(
  () =>
    props.previewResult?.previewKind === 'text' ||
    props.previewResult?.previewKind === 'markdown'
);
const effectiveTextContent = computed(() => {
  if (!props.previewResult) return '';
  if (
    props.previewResult.previewKind === 'text' ||
    props.previewResult.previewKind === 'markdown'
  ) {
    return props.previewResult.textContent ?? '';
  }
  if (props.previewResult.previewKind === 'binary' && props.previewFallbackText) {
    return props.previewFallbackText;
  }
  return '';
});

const showCodeViewer = computed(() => {
  if (!props.previewResult) return false;
  if (isEditableText.value) return !showRendered.value;
  return props.previewResult.previewKind === 'binary' && Boolean(props.previewFallbackText);
});

const untrackedDiffText = computed(() => {
  if (props.diffResult?.available) return '';
  const isUntracked =
    props.diffResult?.reason === 'untracked' || props.statusKind === 'untracked';
  if (!isUntracked || !isEditableText.value) return '';
  return props.previewResult?.textContent ?? '';
});

const canShowStructuredDiff = computed(
  () =>
    Boolean(props.diffResult?.available && props.diffResult.diffText) ||
    (props.diffResult?.reason === 'untracked' && isEditableText.value)
);

const showCodeControls = computed(
  () =>
    (props.previewMode === 'diff' && canShowStructuredDiff.value) ||
    (props.previewMode === 'file' && showCodeViewer.value)
);

const showDiffStats = computed(
  () => props.diffStatsAvailable && (props.diffAdditions > 0 || props.diffDeletions > 0)
);

const isDirty = computed(() => editing.value && draftContent.value !== effectiveTextContent.value);

const copyableContent = computed<string | null>(() => {
  if (props.previewMode === 'diff' && props.diffResult?.available && props.diffResult.diffText) {
    return props.diffResult.diffText;
  }
  if (props.previewMode === 'file' && isEditableText.value) {
    return editing.value ? draftContent.value : effectiveTextContent.value;
  }
  return null;
});

const visualMeta = computed(() =>
  effectivePath.value
    ? resolveFileVisualMeta(effectivePath.value, {
        previewKind: props.previewResult?.previewKind,
      })
    : null
);

const lineCount = computed(() => {
  if (!isEditableText.value) return 0;
  const text = editing.value ? draftContent.value : effectiveTextContent.value;
  if (!text) return 0;
  return text.split(/\r?\n/).length;
});

const footerMeta = computed(() => props.previewMeta);
const footerRightText = computed(() => {
  const parts: string[] = [];
  if (visualMeta.value?.languageLabel) {
    parts.push(visualMeta.value.languageLabel);
  }
  if (props.previewMode === 'file' && lineCount.value > 0) {
    parts.push(t('fileManager.lineCount', { count: lineCount.value }));
  }
  if (props.previewMode === 'diff' && props.diffResult?.comparedTo) {
    parts.push(props.diffResult.comparedTo);
  }
  return parts.join(' · ');
});
const showFooter = computed(() => Boolean(footerMeta.value || footerRightText.value));

watch(
  [effectivePath, () => props.previewMode, () => props.previewResult?.inlineUrl],
  () => {
    editing.value = false;
    draftContent.value = '';
    contentView.value = undefined;
  }
);

watch(
  () => props.previewResult?.textContent,
  next => {
    if (editing.value && !props.saving && next !== undefined && next === draftContent.value) {
      editing.value = false;
    }
  }
);

function setDiffViewStyle(mode: 'unified' | 'split') {
  diffViewStyle.value = mode;
}

function startEditing() {
  draftContent.value = effectiveTextContent.value;
  editing.value = true;
}

function cancelEditing() {
  editing.value = false;
  draftContent.value = '';
}

function saveEditing() {
  if (!editing.value || props.saving || !isDirty.value) return;
  emit('save-content', draftContent.value);
}

async function copyToClipboard(text: string, target: 'path' | 'content') {
  try {
    await navigator.clipboard.writeText(text);
    copiedTarget.value = target;
    if (copyTimer) clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      copiedTarget.value = '';
    }, 1500);
  } catch {
    // Ignore clipboard failure in unsupported contexts.
  }
}

function copyPath() {
  if (effectivePath.value) {
    void copyToClipboard(effectivePath.value, 'path');
  }
}

function copyContent() {
  if (copyableContent.value !== null) {
    void copyToClipboard(copyableContent.value, 'content');
  }
}

function handleMarkdownClick(event: MouseEvent) {
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey
  ) {
    return;
  }
  const path =
    event.target instanceof Element
      ? event.target
          .closest('a[href][data-file-preview-path]')
          ?.getAttribute('data-file-preview-path')
      : null;
  if (path) {
    event.preventDefault();
    emit('open-linked-file', path);
  }
}
</script>

<style scoped>
.file-preview-shell {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  background: var(--app-surface);
  color: var(--app-text-primary);
}

.file-preview-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 40px;
  padding: 5px 12px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface) 92%, var(--app-canvas) 8%);
  flex-shrink: 0;
}

.file-preview-shell.is-mobile .file-preview-header {
  position: sticky;
  top: 0;
  z-index: 2;
  padding-top: calc(6px + env(safe-area-inset-top, 0px));
  flex-wrap: wrap;
}

.file-preview-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
}

.file-preview-path-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.file-preview-breadcrumbs {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  overflow: hidden;
  font-size: 12.5px;
  white-space: nowrap;
}

.file-preview-sep {
  color: var(--app-text-muted);
  opacity: 0.6;
  flex-shrink: 0;
}

.file-preview-crumb {
  border: none;
  background: transparent;
  padding: 1px 3px;
  border-radius: 4px;
  font-size: inherit;
  line-height: 1.3;
  overflow: hidden;
  text-overflow: ellipsis;
}

.file-preview-crumb.is-dir {
  color: var(--app-text-muted);
  cursor: pointer;
  flex-shrink: 1;
  min-width: 18px;
}

.file-preview-crumb.is-dir:hover {
  color: var(--app-text-primary);
  background: var(--app-surface-hover);
}

.file-preview-crumb.is-dir-static {
  color: var(--app-text-muted);
  flex-shrink: 1;
  min-width: 18px;
}

.file-preview-crumb.is-leaf {
  color: var(--app-text-primary);
  font-weight: 600;
  flex-shrink: 0;
}

.file-preview-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  font-weight: 600;
}

.preview-status-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 4px;
  font-size: 10.5px;
  font-weight: 700;
  flex-shrink: 0;
}

.preview-status-badge.status-modified,
.preview-status-badge.status-dirty {
  background: color-mix(in srgb, var(--app-warning, #d97706) 16%, transparent);
  color: var(--app-warning, #b45309);
}

.preview-status-badge.status-added,
.preview-status-badge.status-untracked {
  background: color-mix(in srgb, var(--app-change-addition, #15803d) 16%, transparent);
  color: var(--app-change-addition, #15803d);
}

.preview-status-badge.status-deleted,
.preview-status-badge.status-conflicted {
  background: color-mix(in srgb, var(--app-change-deletion, #dc2626) 16%, transparent);
  color: var(--app-change-deletion, #dc2626);
}

.preview-status-badge.status-renamed {
  background: color-mix(in srgb, var(--app-info, #0284c7) 16%, transparent);
  color: var(--app-info, #0284c7);
}

.preview-diff-stats {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.stat-add {
  color: var(--app-change-addition, #15803d);
}

.stat-del {
  color: var(--app-change-deletion, #dc2626);
}

.preview-dirty-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--app-warning, #d97706);
  flex-shrink: 0;
}

.file-preview-controls {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
}

.preview-btn-group {
  display: inline-flex;
  align-items: center;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  overflow: hidden;
}

.preview-btn-group .preview-icon-btn {
  width: 24px;
  height: 24px;
  border-radius: 0;
}

.preview-btn-group .preview-icon-btn + .preview-icon-btn {
  border-left: 1px solid var(--app-border);
}

.preview-segmented {
  display: inline-flex;
  align-items: center;
  padding: 2px;
  border-radius: 6px;
  background: var(--app-surface-sunken);
  border: 1px solid color-mix(in srgb, var(--app-border) 80%, transparent);
  gap: 2px;
}

.preview-seg-btn {
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-secondary);
  font-size: 11.5px;
  font-weight: 500;
  padding: 2px 8px;
  line-height: 1.4;
  cursor: pointer;
  transition:
    background 120ms ease,
    color 120ms ease;
}

.preview-seg-btn:hover {
  color: var(--app-text-primary);
}

.preview-seg-btn.is-active {
  background: var(--app-surface-raised);
  color: var(--app-text-primary);
  font-weight: 600;
  box-shadow: 0 1px 2px color-mix(in srgb, var(--app-shadow, rgba(0, 0, 0, 0.12)) 60%, transparent);
}

.preview-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--app-text-secondary);
  cursor: pointer;
  transition:
    background 120ms ease,
    color 120ms ease;
}

.preview-icon-btn:hover:not(:disabled) {
  background: var(--app-surface-hover);
  color: var(--app-text-primary);
}

.preview-icon-btn.is-active {
  background: var(--app-accent-soft);
  color: var(--app-accent);
}

.preview-icon-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.preview-back-btn {
  margin-left: -4px;
}

.file-preview-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
  overflow: auto;
  padding: 16px 20px;
  -webkit-overflow-scrolling: touch;
  scrollbar-width: thin;
}

.file-preview-body.is-flush {
  padding: 0;
}

.file-preview-body.is-media {
  padding: 16px;
}

.file-preview-image-stage {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 1;
  min-height: 240px;
  padding: 16px;
  border-radius: 10px;
  background:
    linear-gradient(45deg, color-mix(in srgb, var(--app-border) 35%, transparent) 25%, transparent 25%),
    linear-gradient(-45deg, color-mix(in srgb, var(--app-border) 35%, transparent) 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, color-mix(in srgb, var(--app-border) 35%, transparent) 75%),
    linear-gradient(-45deg, transparent 75%, color-mix(in srgb, var(--app-border) 35%, transparent) 75%);
  background-size: 16px 16px;
  background-position: 0 0, 0 8px, 8px -8px, -8px 0;
}

.file-preview-image {
  display: block;
  max-width: 100%;
  max-height: 75vh;
  object-fit: contain;
  border-radius: 6px;
  cursor: zoom-in;
}

.file-preview-frame {
  flex: 1;
  width: 100%;
  min-height: 480px;
  border: 1px solid var(--app-border);
  border-radius: 8px;
  background: var(--app-surface-sunken);
}

.file-preview-html {
  flex: 1;
  width: 100%;
  min-height: 0;
  border: 0;
  background: white;
}

.file-preview-media {
  width: 100%;
  max-width: 720px;
  margin: auto;
  border-radius: 10px;
  background: var(--app-surface-sunken);
}

.file-preview-markdown {
  max-width: 860px;
  width: 100%;
  margin: 0 auto;
  font-size: 14px;
  line-height: 1.7;
}

.file-preview-binary {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  margin: auto;
  color: var(--app-text-secondary);
  font-size: 13px;
}

.file-preview-truncated {
  padding: 6px 12px;
  border-top: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-warning, #d97706) 10%, var(--app-surface));
  color: var(--app-warning, #b45309);
  font-size: 12px;
  flex-shrink: 0;
}

.file-preview-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 1;
  min-height: 220px;
  padding: 20px;
  color: var(--app-text-muted);
}

.preview-empty-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  max-width: 340px;
  text-align: center;
}

.preview-empty-icon {
  opacity: 0.38;
}

.preview-empty-text {
  margin: 0;
  font-size: 13px;
  color: var(--app-text-secondary);
}

.file-preview-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 26px;
  padding: 0 12px;
  border-top: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface) 88%, var(--app-surface-sunken) 12%);
  color: var(--app-text-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.file-preview-footer-meta,
.file-preview-footer-right {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 820px) {
  .file-preview-header {
    padding: 6px 10px;
    gap: 6px;
  }

  .file-preview-body {
    padding: 12px;
  }

  .file-preview-footer {
    padding: 0 10px;
  }
}
</style>
