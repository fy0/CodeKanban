<template>
  <div class="file-manager-panel" :class="{ 'is-resizing': isSidebarResizing }">
    <div class="file-manager-workbench">
      <!-- Left Explorer Sidebar -->
      <aside
        class="explorer-sidebar"
        :class="{ 'is-drag-over': isDragOver }"
        :style="useMobilePreview ? undefined : { width: `${sidebarWidth}px` }"
        :data-drop-label="dropOverlayLabel"
        @dragenter.prevent="handleDragEnter"
        @dragover.prevent="handleDragOver"
        @dragleave.prevent="handleDragLeave"
        @drop.prevent="handleDrop"
        @contextmenu.prevent="openBackgroundContextMenu"
      >
        <input
          ref="fileInputRef"
          class="file-upload-input"
          type="file"
          multiple
          @change="handleFileInputChange"
        />

        <!-- Compact Header Row 1: Scope + Action Icons -->
        <div class="explorer-header">
          <div class="explorer-scope-wrap">
            <n-select
              v-if="scopes.length > 1"
              size="tiny"
              class="explorer-scope-select"
              :value="activeScope?.id || null"
              :options="scopeOptions"
              :disabled="loading"
              :consistent-menu-width="false"
              @update:value="handleScopeChange"
            />
            <div v-else class="explorer-scope-title" :title="activeScope?.rootPath || ''">
              <n-icon :size="14" class="explorer-scope-icon"><FolderOutline /></n-icon>
              <span>{{ activeScope?.label || t('fileManager.rootLabel') }}</span>
            </div>
          </div>

          <div class="explorer-header-actions">
            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="!activeScope"
                  :aria-label="t('fileManager.newFile')"
                  @click="openCreateFileDialog(targetDirectoryForCreation)"
                >
                  <n-icon :size="15"><DocumentOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.newFile') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="!activeScope"
                  :aria-label="t('fileManager.newFolder')"
                  @click="openCreateDirectoryDialog(targetDirectoryForCreation)"
                >
                  <n-icon :size="15"><FolderOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.newFolder') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="!activeScope"
                  :aria-label="t('fileManager.upload')"
                  @click="openFilePicker(targetDirectoryForCreation)"
                >
                  <n-icon :size="15"><CloudUploadOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.upload') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="loading || isSearchActive"
                  :aria-label="t('fileManager.collapseAll')"
                  @click="collapseAllFolders"
                >
                  <n-icon :size="15"><ContractOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.collapseAll') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :class="{ 'is-active': selectionMode }"
                  :aria-pressed="selectionMode"
                  :aria-label="t('fileManager.multiSelect')"
                  @click="toggleSelectionMode"
                >
                  <n-icon :size="15"><CheckboxOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.multiSelect') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :class="{ 'is-spinning': loading }"
                  :disabled="loading"
                  :aria-label="t('fileManager.refresh')"
                  @click="handleRefresh"
                >
                  <n-icon :size="15"><RefreshOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.refresh') }}
            </n-tooltip>
          </div>
        </div>

        <!-- Compact Header Row 2: Search -->
        <div class="explorer-search-bar">
          <n-input
            v-model:value="searchKeyword"
            size="small"
            clearable
            class="explorer-search-input"
            :placeholder="t('fileManager.searchPlaceholder')"
          >
            <template #prefix>
              <n-icon :size="14" class="explorer-search-icon"><SearchOutline /></n-icon>
            </template>
            <template #suffix>
              <n-tooltip placement="bottom" :delay="300">
                <template #trigger>
                  <button
                    type="button"
                    class="regex-toggle-btn"
                    :class="{ 'is-active': searchUseRegex }"
                    :aria-pressed="searchUseRegex"
                    @click.stop="searchUseRegex = !searchUseRegex"
                  >
                    .*
                  </button>
                </template>
                {{ t('fileManager.regexSearch') }}
              </n-tooltip>
            </template>
          </n-input>
        </div>

        <!-- Tree / Search Results Scroll Area -->
        <n-spin :show="(loading && displayTreeNodes.length === 0) || searchLoading" class="explorer-spin">
          <div
            ref="treeScrollRef"
            class="explorer-tree-scroll"
            role="tree"
            tabindex="0"
            @keydown="handleTreeKeydown"
          >
            <div v-if="displayErrorMessage" class="explorer-state-box">
              <n-alert type="error" :show-icon="false">{{ displayErrorMessage }}</n-alert>
            </div>
            <div v-else-if="displayTreeNodes.length === 0 && !loading && !searchLoading" class="explorer-state-box">
              <span class="explorer-empty-text">{{
                isSearchActive ? t('gitChanges.emptySearch') : t('fileManager.empty')
              }}</span>
            </div>
            <div v-else class="explorer-tree-list">
              <div v-if="isSearchActive && searchResult?.truncated" class="explorer-search-notice">
                {{ t('fileManager.searchResultTruncated') }}
              </div>

              <div
                v-for="node in displayTreeNodes"
                :key="node.path"
                :data-tree-path="node.path"
                role="treeitem"
                :aria-expanded="node.isDirectory ? node.expanded : undefined"
                :aria-selected="isTreeNodeActive(node)"
                class="explorer-row"
                :class="{
                  'is-active': isTreeNodeActive(node),
                  'is-selected': selectedPaths.includes(node.path),
                  'is-hidden-entry': node.entry.hidden,
                  [`git-status-${node.entry.gitStatus?.kind}`]: Boolean(node.entry.gitStatus),
                }"
                :title="buildNodeTooltip(node.entry)"
                @click="handleTreeRowClick(node, $event)"
                @contextmenu.prevent.stop="openRowContextMenu(node, $event)"
              >
                <!-- Multi-select checkbox (only visible in selection mode) -->
                <label v-if="selectionMode" class="row-checkbox" @click.stop>
                  <input
                    type="checkbox"
                    :checked="selectedPaths.includes(node.path)"
                    @change="event => handleEntryCheckboxChange(node.path, event)"
                  />
                </label>

                <!-- Indentation + Vertical Guides -->
                <span
                  v-if="!isSearchActive && node.depth > 0"
                  class="row-indent-guides"
                  aria-hidden="true"
                >
                  <span v-for="level in node.depth" :key="level" class="indent-guide"></span>
                </span>

                <!-- Expand/Collapse Chevron -->
                <span
                  v-if="!isSearchActive"
                  class="row-chevron"
                  :class="{ 'is-placeholder': !node.isDirectory, 'is-loading': node.loading }"
                  @click.stop="toggleTreeNode(node)"
                >
                  <n-icon v-if="node.isDirectory" :size="12">
                    <ChevronDownOutline v-if="node.expanded" />
                    <ChevronForwardOutline v-else />
                  </n-icon>
                </span>

                <!-- File/Folder Icon -->
                <FileEntryIcon
                  :path="node.entry.path"
                  :kind="node.entry.kind"
                  :preview-kind="node.entry.previewKind"
                  :expanded="node.expanded"
                  :size="15"
                />

                <!-- Name (+ parent path in search mode) -->
                <span class="row-label-wrap">
                  <span class="row-name">{{ node.entry.name }}</span>
                  <span v-if="isSearchActive && parentDirectoryPath(node.path)" class="row-search-dir">
                    {{ parentDirectoryPath(node.path) }}
                  </span>
                </span>

                <!-- Git Status Letter -->
                <span
                  v-if="node.entry.gitStatus"
                  class="row-git-letter"
                  :class="`status-${node.entry.gitStatus.kind}`"
                  :title="t(`fileManager.gitStatus.${node.entry.gitStatus.kind}`)"
                >
                  {{ resolveGitStatusLetter(node.entry.gitStatus.kind) }}
                </span>

                <!-- Hover quick menu trigger -->
                <button
                  type="button"
                  class="row-more-btn"
                  :aria-label="t('fileManager.moreActions')"
                  @click.stop="openRowContextMenu(node, $event)"
                >
                  <n-icon :size="14"><EllipsisHorizontal /></n-icon>
                </button>
              </div>
            </div>
          </div>
        </n-spin>

        <!-- Slide-up Bulk Selection Bar (only shown when items selected) -->
        <div v-if="selectionMode || selectedEntries.length > 0" class="explorer-selection-bar">
          <span class="selection-bar-count">
            {{ t('fileManager.selectedCount', { count: selectedEntries.length }) }}
          </span>
          <div class="selection-bar-actions">
            <n-tooltip placement="top" :delay="250">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="selectedEntries.length === 0"
                  :aria-label="t('fileManager.download')"
                  @click="handleDownloadSelected"
                >
                  <n-icon :size="14"><DownloadOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.download') }}
            </n-tooltip>
            <n-tooltip placement="top" :delay="250">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="selectedEntries.length === 0"
                  :aria-label="t('fileManager.zipDownload')"
                  @click="handleZipDownloadSelected"
                >
                  <n-icon :size="14"><ArchiveOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.zipDownload') }}
            </n-tooltip>
            <n-tooltip placement="top" :delay="250">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn"
                  :disabled="selectedEntries.length === 0"
                  :aria-label="t('fileManager.moveTo')"
                  @click="openMoveDialog(selectedEntries)"
                >
                  <n-icon :size="14"><MoveOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.moveTo') }}
            </n-tooltip>
            <n-tooltip placement="top" :delay="250">
              <template #trigger>
                <button
                  type="button"
                  class="explorer-icon-btn is-danger"
                  :disabled="selectedEntries.length === 0"
                  :aria-label="t('fileManager.delete')"
                  @click="confirmDeleteEntries(selectedEntries)"
                >
                  <n-icon :size="14"><TrashOutline /></n-icon>
                </button>
              </template>
              {{ t('fileManager.delete') }}
            </n-tooltip>
            <button
              type="button"
              class="explorer-icon-btn"
              :title="t('common.close')"
              @click="exitSelectionMode"
            >
              <n-icon :size="14"><CloseOutline /></n-icon>
            </button>
          </div>
        </div>
      </aside>

      <!-- Draggable Split Resizer -->
      <div
        v-if="!useMobilePreview"
        class="workbench-resizer"
        :class="{ 'is-dragging': isSidebarResizing }"
        role="separator"
        aria-orientation="vertical"
        @mousedown="startSidebarResize"
        @dblclick="resetSidebarWidth"
      ></div>

      <!-- Right Preview / Editor Pane -->
      <section v-if="!useMobilePreview" class="explorer-preview-pane">
        <FilePreviewSurface
          :preview-result="previewResult"
          :preview-loading="previewLoading"
          :preview-error="previewError"
          :preview-fallback-text="previewFallbackText"
          :rendered-markdown="renderedMarkdown"
          :preview-meta="previewMetaText"
          :empty-label="t('fileManager.previewEmpty')"
          :binary-preview-hint="t('fileManager.binaryPreviewHint')"
          :preview-truncated-label="t('fileManager.previewTruncated')"
          :download-label="t('fileManager.download')"
          :preview-mode="previewMode"
          :show-diff-toggle="showDiffToggle"
          :file-label="t('fileManager.fileView')"
          :diff-label="t('fileManager.diffView')"
          :diff-result="diffResult"
          :diff-loading="diffLoading"
          :diff-error="diffError"
          :diff-unavailable-text="diffUnavailableText"
          :file-path="previewPath"
          :status-kind="activePreviewGitStatus?.kind"
          :status-letter="activePreviewGitStatus ? resolveGitStatusLetter(activePreviewGitStatus.kind) : ''"
          :status-title="activePreviewGitStatus ? t(`fileManager.gitStatus.${activePreviewGitStatus.kind}`) : ''"
          :can-edit="true"
          :saving="savingFile"
          :can-reveal-directory="true"
          @mode-change="handlePreviewModeChange"
          @download="downloadPreviewItem"
          @image-preview="openImagePreviewModal"
          @open-linked-file="openLinkedFile"
          @save-content="handleSaveFileContent"
          @reveal-directory="revealDirectoryInTree"
        />
      </section>
    </div>

    <!-- Context Menu -->
    <n-dropdown
      placement="bottom-start"
      trigger="manual"
      :x="contextMenuX"
      :y="contextMenuY"
      :options="contextMenuOptions"
      :show="contextMenuVisible"
      @clickoutside="contextMenuVisible = false"
      @select="handleContextMenuSelect"
    />

    <!-- Mobile Fullscreen Preview Modal -->
    <n-modal
      :show="mobilePreviewVisible"
      preset="card"
      class="file-mobile-preview-modal"
      :bordered="false"
      :closable="false"
      @update:show="handleMobilePreviewVisibilityChange"
    >
      <FilePreviewSurface
        class="file-mobile-preview-surface"
        :preview-result="previewResult"
        :preview-loading="previewLoading"
        :preview-error="previewError"
        :preview-fallback-text="previewFallbackText"
        :rendered-markdown="renderedMarkdown"
        :preview-meta="previewMetaText"
        :empty-label="t('fileManager.previewEmpty')"
        :binary-preview-hint="t('fileManager.binaryPreviewHint')"
        :preview-truncated-label="t('fileManager.previewTruncated')"
        :download-label="t('fileManager.download')"
        :preview-mode="previewMode"
        :show-diff-toggle="showDiffToggle"
        :file-label="t('fileManager.fileView')"
        :diff-label="t('fileManager.diffView')"
        :diff-result="diffResult"
        :diff-loading="diffLoading"
        :diff-error="diffError"
        :diff-unavailable-text="diffUnavailableText"
        :file-path="previewPath"
        :status-kind="activePreviewGitStatus?.kind"
        :status-letter="activePreviewGitStatus ? resolveGitStatusLetter(activePreviewGitStatus.kind) : ''"
        :back-label="t('common.back')"
        :fallback-title="t('fileManager.previewTitle')"
        :mobile="true"
        :show-back-button="true"
        :can-edit="true"
        :saving="savingFile"
        @close="closeMobilePreview"
        @mode-change="handlePreviewModeChange"
        @download="downloadPreviewItem"
        @image-preview="openImagePreviewModal"
        @open-linked-file="openLinkedFile"
        @save-content="handleSaveFileContent"
      />
    </n-modal>

    <!-- Image Zoom Modal -->
    <n-modal
      v-model:show="imagePreviewVisible"
      preset="card"
      class="file-image-modal"
      :bordered="false"
    >
      <template #header>
        <span class="file-image-modal-title">{{
          previewResult?.entry.name || t('fileManager.previewKind.image')
        }}</span>
      </template>
      <img
        v-if="previewResult?.previewKind === 'image'"
        :src="previewResult.inlineUrl"
        :alt="previewResult.entry.name"
        class="file-image-modal-image"
      />
    </n-modal>

    <!-- Compact Transfer Queue Drawer -->
    <div v-if="projectTasks.length" class="file-transfer-queue">
      <div class="file-transfer-queue-header">
        <span>{{ t('fileManager.transferQueue') }} ({{ projectTasks.length }})</span>
        <n-button text size="tiny" @click="fileManagerStore.clearFinishedTasks(props.projectId)">
          {{ t('fileManager.clearFinished') }}
        </n-button>
      </div>
      <div class="file-transfer-items">
        <div v-for="task in projectTasks" :key="task.id" class="file-transfer-item">
          <div class="file-transfer-main">
            <div class="file-transfer-name">{{ task.name }}</div>
            <div class="file-transfer-meta">
              {{ t(`fileManager.transferDirection.${task.direction}`) }} ·
              {{ formatTransferStatus(task) }} ·
              <span v-if="task.total">{{ formatBytes(task.loaded) }} / {{ formatBytes(task.total) }}</span>
              <span v-else>{{ formatBytes(task.loaded) }}</span>
              <span v-if="task.speed > 0"> · {{ formatSpeed(task.speed) }}</span>
            </div>
            <n-progress
              type="line"
              :height="4"
              :percentage="task.progress ?? 0"
              :show-indicator="false"
              :status="resolveTransferProgressStatus(task)"
            />
            <div v-if="task.error" class="file-transfer-error">{{ task.error }}</div>
          </div>
          <div class="file-transfer-actions">
            <n-button
              v-if="task.direction === 'upload' && task.status === 'running'"
              quaternary
              size="tiny"
              @click="fileManagerStore.pauseTask(task.id)"
            >
              {{ t('fileManager.pause') }}
            </n-button>
            <n-button
              v-if="task.direction === 'upload' && task.status === 'paused'"
              quaternary
              size="tiny"
              @click="fileManagerStore.resumeTask(task.id)"
            >
              {{ t('fileManager.resume') }}
            </n-button>
            <n-button
              v-if="task.status === 'queued' || task.status === 'running' || task.status === 'paused'"
              quaternary
              size="tiny"
              @click="fileManagerStore.cancelTask(task.id)"
            >
              {{ t('common.cancel') }}
            </n-button>
            <n-button
              v-if="task.status === 'failed' || task.status === 'canceled'"
              quaternary
              size="tiny"
              @click="fileManagerStore.retryTask(task.id)"
            >
              {{ t('fileManager.retry') }}
            </n-button>
            <n-button
              v-if="task.status === 'completed' || task.status === 'failed' || task.status === 'canceled'"
              quaternary
              size="tiny"
              @click="fileManagerStore.removeTask(task.id)"
            >
              {{ t('common.close') }}
            </n-button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useStorage } from '@vueuse/core';
import { useDialog, useMessage, NInput, type DropdownOption } from 'naive-ui';
import {
  ArchiveOutline,
  CheckboxOutline,
  ChevronDownOutline,
  ChevronForwardOutline,
  CloseOutline,
  CloudUploadOutline,
  ContractOutline,
  DocumentOutline,
  DownloadOutline,
  EllipsisHorizontal,
  FolderOutline,
  MoveOutline,
  RefreshOutline,
  SearchOutline,
  TrashOutline,
} from '@vicons/ionicons5';
import { storeToRefs } from 'pinia';
import { useLocale } from '@/composables/useLocale';
import { useResponsive } from '@/composables/useResponsive';
import { useProjectStore } from '@/stores/project';
import { useFileManagerStore, type FileManagerOpenRequest } from '@/stores/fileManager';
import { fileManagerApi } from '@/api/fileManager';
import { renderFileManagerMarkdown } from '@/components/files/fileManagerMarkdown';
import {
  resolveDiffUnavailableReasonKey,
  resolveGitStatusLetter,
  resolvePreviewGitStatus,
  shouldRequestFileDiff,
  type FilePreviewMode,
} from '@/components/files/fileManagerDiff';
import FileEntryIcon from '@/components/files/FileEntryIcon.vue';
import FilePreviewSurface from '@/components/files/FilePreviewSurface.vue';
import type {
  FileManagerDiffResult,
  FileManagerEntry,
  FileManagerListResult,
  FileManagerPreviewResult,
  FileManagerSearchResult,
  FileTransferTask,
} from '@/types/fileManager';

const MOBILE_PREVIEW_MAX_WIDTH = 900;
const MOBILE_PREVIEW_HISTORY_STATE_KEY = '__codekanbanFilePreview';
const SEARCH_DEBOUNCE_MS = 260;
const SIDEBAR_MIN_WIDTH = 200;
const SIDEBAR_MAX_WIDTH = 520;
const SIDEBAR_DEFAULT_WIDTH = 280;

const props = withDefaults(
  defineProps<{
    projectId: string;
    isActive?: boolean;
  }>(),
  {
    isActive: true,
  }
);

const message = useMessage();
const dialog = useDialog();
const projectStore = useProjectStore();
const fileManagerStore = useFileManagerStore();
const { selectedWorktreeId } = storeToRefs(projectStore);
const { t } = useLocale();
const { windowWidth } = useResponsive();

const sidebarWidth = useStorage<number>('codekanban-files-sidebar-width', SIDEBAR_DEFAULT_WIDTH);
const isSidebarResizing = ref(false);
const treeScrollRef = ref<HTMLDivElement | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
const uploadTargetDirectory = ref('');

const selectionMode = ref(false);
const selectedPaths = ref<string[]>([]);
const focusedPath = ref('');
const previewPath = ref('');
const previewMode = ref<FilePreviewMode>('file');
const previewResult = ref<FileManagerPreviewResult | null>(null);
const previewLoading = ref(false);
const previewError = ref('');
const previewFallbackText = ref('');
const diffResult = ref<FileManagerDiffResult | null>(null);
const diffLoading = ref(false);
const diffError = ref('');
const savingFile = ref(false);
const mobilePreviewVisible = ref(false);
const mobilePreviewHistoryActive = ref(false);
const mobilePreviewClosingFromHistory = ref(false);
const imagePreviewVisible = ref(false);

const searchKeyword = ref('');
const searchUseRegex = ref(false);
const searchResult = ref<FileManagerSearchResult | null>(null);
const searchLoading = ref(false);
const searchErrorMessage = ref('');
const isDragOver = ref(false);

const contextMenuVisible = ref(false);
const contextMenuX = ref(0);
const contextMenuY = ref(0);
const contextMenuNode = ref<VisibleTreeNode | null>(null);

let dragDepth = 0;
let previewRequestToken = 0;
let searchRequestToken = 0;
let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;

type TreeNodeState = {
  path: string;
  entry: FileManagerEntry;
  isDirectory: boolean;
  expanded: boolean;
  loaded: boolean;
  loading: boolean;
  children: string[];
};

type VisibleTreeNode = {
  path: string;
  depth: number;
  entry: FileManagerEntry;
  isDirectory: boolean;
  expanded: boolean;
  loading: boolean;
};

const treeNodeMap = ref<Record<string, TreeNodeState>>({});
const treeRoots = ref<string[]>([]);

const listResult = computed(() => fileManagerStore.getList(props.projectId));
const activeScope = computed(() => fileManagerStore.getActiveScope(props.projectId));
const scopes = computed(() => fileManagerStore.getScopes(props.projectId));
const loading = computed(() => fileManagerStore.getLoading(props.projectId));
const errorMessage = computed(() => fileManagerStore.getError(props.projectId));
const projectTasks = computed(() => fileManagerStore.getTransferTasks(props.projectId));
const useMobilePreview = computed(() => windowWidth.value <= MOBILE_PREVIEW_MAX_WIDTH);

const scopeOptions = computed(() =>
  scopes.value.map(scope => ({
    label: scope.label,
    value: scope.id,
  }))
);

const normalizedSearch = computed(() => searchKeyword.value.trim().toLowerCase());
const isSearchActive = computed(() => normalizedSearch.value.length > 0);
const displayErrorMessage = computed(() => searchErrorMessage.value || errorMessage.value);

const selectedEntries = computed(() =>
  selectedPaths.value
    .map(
      path =>
        treeNodeMap.value[path]?.entry ??
        searchResult.value?.entries.find(entry => entry.path === path)
    )
    .filter((entry): entry is FileManagerEntry => Boolean(entry))
);

const targetDirectoryForCreation = computed(() => {
  const focused = focusedPath.value ? treeNodeMap.value[focusedPath.value] : null;
  if (focused) {
    return focused.isDirectory ? focused.path : parentDirectoryPath(focused.path);
  }
  if (previewPath.value) {
    return parentDirectoryPath(previewPath.value);
  }
  return '';
});

const dropOverlayLabel = computed(() => {
  const dir = targetDirectoryForCreation.value;
  return dir ? `${t('fileManager.dropFiles')} (${dir})` : t('fileManager.dropFiles');
});

const visibleTreeNodes = computed<VisibleTreeNode[]>(() => {
  const output: VisibleTreeNode[] = [];
  const visit = (path: string, depth: number) => {
    const node = treeNodeMap.value[path];
    if (!node) return;
    output.push({
      path: node.path,
      depth,
      entry: node.entry,
      isDirectory: node.isDirectory,
      expanded: node.expanded,
      loading: node.loading,
    });
    if (node.isDirectory && node.expanded) {
      for (const childPath of node.children) {
        visit(childPath, depth + 1);
      }
    }
  };
  for (const rootPath of treeRoots.value) {
    visit(rootPath, 0);
  }
  return output;
});

const searchTreeNodes = computed<VisibleTreeNode[]>(() =>
  (searchResult.value?.entries ?? []).map(entry => ({
    path: entry.path,
    depth: 0,
    entry,
    isDirectory: entry.kind === 'directory',
    expanded: false,
    loading: false,
  }))
);

const displayTreeNodes = computed<VisibleTreeNode[]>(() =>
  isSearchActive.value ? searchTreeNodes.value : visibleTreeNodes.value
);

const activeTreeEntry = computed<FileManagerEntry | null>(() => {
  if (!previewPath.value) return null;
  return (
    treeNodeMap.value[previewPath.value]?.entry ??
    searchResult.value?.entries.find(entry => entry.path === previewPath.value) ??
    previewResult.value?.entry ??
    null
  );
});

const activePreviewGitStatus = computed(() =>
  resolvePreviewGitStatus(activeTreeEntry.value?.gitStatus, diffResult.value)
);

const showDiffToggle = computed(() =>
  Boolean(
    previewResult.value &&
      (shouldRequestFileDiff(activeTreeEntry.value) || Boolean(diffResult.value?.available))
  )
);

const diffUnavailableText = computed(() =>
  t(resolveDiffUnavailableReasonKey(diffResult.value?.reason))
);

const renderedMarkdown = computed(() => {
  const preview = previewResult.value;
  const scope = activeScope.value;
  if (preview?.previewKind !== 'markdown' || !scope) {
    return '';
  }
  return renderFileManagerMarkdown(
    preview.textContent ?? '',
    preview.entry.path,
    props.projectId,
    scope.id
  );
});

const previewMetaText = computed(() =>
  previewResult.value ? buildPreviewMeta(previewResult.value.entry) : ''
);

const contextMenuOptions = computed<DropdownOption[]>(() => {
  const node = contextMenuNode.value;
  if (!node) {
    return [
      { label: t('fileManager.newFile'), key: 'new-file' },
      { label: t('fileManager.newFolder'), key: 'new-folder' },
      { label: t('fileManager.upload'), key: 'upload' },
      { type: 'divider', key: 'd-bg' },
      { label: t('fileManager.refresh'), key: 'refresh' },
    ];
  }
  const items: DropdownOption[] = [];
  if (node.isDirectory) {
    items.push(
      { label: t('fileManager.newFile'), key: 'new-file' },
      { label: t('fileManager.newFolder'), key: 'new-folder' },
      { label: t('fileManager.uploadHere'), key: 'upload' },
      { type: 'divider', key: 'd-dir' }
    );
  } else {
    items.push(
      { label: t('fileManager.download'), key: 'download' },
      { type: 'divider', key: 'd-file' }
    );
  }
  items.push(
    { label: t('fileManager.copyPath'), key: 'copy-path' },
    { label: t('fileManager.rename'), key: 'rename' },
    { label: t('fileManager.copyTo'), key: 'copy' },
    { label: t('fileManager.moveTo'), key: 'move' },
    { type: 'divider', key: 'd-del' },
    { label: t('fileManager.delete'), key: 'delete' }
  );
  return items;
});

function parentDirectoryPath(path: string) {
  const segments = path.split('/').filter(Boolean);
  segments.pop();
  return segments.join('/');
}

function upsertTreeNodes(entries: FileManagerEntry[], parentPath = '') {
  if (parentPath) {
    const parentNode = treeNodeMap.value[parentPath];
    if (parentNode) {
      parentNode.children = entries.map(item => item.path);
      parentNode.loaded = true;
      parentNode.loading = false;
    }
  } else {
    treeRoots.value = entries.map(item => item.path);
  }
  for (const entry of entries) {
    const current = treeNodeMap.value[entry.path];
    treeNodeMap.value[entry.path] = {
      path: entry.path,
      entry: {
        ...entry,
        gitStatus: entry.gitStatus ?? current?.entry.gitStatus,
      },
      isDirectory: entry.kind === 'directory',
      expanded: current?.expanded ?? false,
      loaded: current?.loaded ?? false,
      loading: false,
      children: current?.children ?? [],
    };
  }
}

async function loadDirectoryStatuses(scopeId: string, directoryPath: string) {
  try {
    const response = await fileManagerApi.statuses(props.projectId, scopeId, directoryPath);
    const statusMap = new Map(response.statuses.map(item => [item.path, item.status]));
    const childPaths = directoryPath
      ? (treeNodeMap.value[directoryPath]?.children ?? [])
      : treeRoots.value;
    for (const childPath of childPaths) {
      const node = treeNodeMap.value[childPath];
      if (!node || node.isDirectory) continue;
      node.entry = { ...node.entry, gitStatus: statusMap.get(childPath) };
    }
  } catch {
    // Advisory statuses; ignore slow/unavailable git.
  }
}

async function loadDirectoryIntoTree(scopeId: string, dirPath: string) {
  const result = await fileManagerApi.list(props.projectId, scopeId, dirPath);
  upsertTreeNodes(result.entries, dirPath);
  void loadDirectoryStatuses(scopeId, dirPath);
  return result;
}

async function ensureRootLoaded(options?: { scopeId?: string }) {
  if (!props.projectId || !props.isActive) return;
  const result = await fileManagerStore.loadDirectory(props.projectId, {
    scopeId: options?.scopeId,
    path: '',
    preferredWorktreeId: selectedWorktreeId.value ?? undefined,
  });
  if (!result) {
    treeNodeMap.value = {};
    treeRoots.value = [];
    return;
  }
  upsertTreeNodes(result.entries, '');
  void loadDirectoryStatuses(result.scope.id, '');
}

async function refreshExpandedDirectories() {
  if (!activeScope.value) return;
  const scopeId = activeScope.value.id;
  await ensureRootLoaded({ scopeId });
  const expandedDirs = Object.values(treeNodeMap.value)
    .filter(node => node.isDirectory && node.expanded)
    .sort((a, b) => a.path.split('/').length - b.path.split('/').length);
  for (const dir of expandedDirs) {
    if (!treeNodeMap.value[dir.path]) continue;
    try {
      await loadDirectoryIntoTree(scopeId, dir.path);
    } catch {
      // Directory might have been removed externally.
    }
  }
}

async function handleRefresh() {
  try {
    await refreshExpandedDirectories();
    if (isSearchActive.value) {
      void runSearch();
    }
    if (previewPath.value && activeScope.value) {
      await loadPreviewAndDiff(previewPath.value, activeScope.value.id, { preserveMode: true });
    }
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

async function handleScopeChange(scopeId: string | null) {
  if (!scopeId) return;
  try {
    treeNodeMap.value = {};
    treeRoots.value = [];
    selectedPaths.value = [];
    focusedPath.value = '';
    clearPreviewState();
    clearSearchState();
    await ensureRootLoaded({ scopeId });
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

function collapseAllFolders() {
  for (const node of Object.values(treeNodeMap.value)) {
    if (node.isDirectory) {
      node.expanded = false;
    }
  }
}

function toggleSelectionMode() {
  selectionMode.value = !selectionMode.value;
  if (!selectionMode.value) {
    selectedPaths.value = [];
  }
}

function exitSelectionMode() {
  selectionMode.value = false;
  selectedPaths.value = [];
}

function toggleSelection(path: string, checked: boolean) {
  if (checked) {
    selectedPaths.value = Array.from(new Set([...selectedPaths.value, path]));
  } else {
    selectedPaths.value = selectedPaths.value.filter(item => item !== path);
  }
}

function handleEntryCheckboxChange(path: string, event: Event) {
  toggleSelection(path, (event.target as HTMLInputElement | null)?.checked === true);
}

function isTreeNodeActive(node: VisibleTreeNode) {
  if (node.isDirectory) {
    return focusedPath.value === node.path && previewPath.value !== node.path;
  }
  return previewPath.value === node.path;
}

async function toggleTreeNode(node: VisibleTreeNode) {
  if (!node.isDirectory || isSearchActive.value || !activeScope.value) return;
  const state = treeNodeMap.value[node.path];
  if (!state) return;
  state.expanded = !state.expanded;
  if (!state.expanded || state.loaded || state.loading) return;
  state.loading = true;
  try {
    await loadDirectoryIntoTree(activeScope.value.id, state.path);
  } catch (error) {
    state.loading = false;
    state.expanded = false;
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

async function revealDirectoryInTree(dirPath: string) {
  if (!activeScope.value) return;
  if (isSearchActive.value) {
    searchKeyword.value = '';
    clearSearchState();
  }
  const scopeId = activeScope.value.id;
  if (treeRoots.value.length === 0) {
    await ensureRootLoaded({ scopeId });
  }
  const segments = dirPath.split('/').filter(Boolean);
  let cursor = '';
  for (const segment of segments) {
    cursor = cursor ? `${cursor}/${segment}` : segment;
    const node = treeNodeMap.value[cursor];
    if (!node || !node.isDirectory) break;
    node.expanded = true;
    if (!node.loaded) {
      node.loading = true;
      await loadDirectoryIntoTree(scopeId, cursor);
    }
  }
  focusedPath.value = dirPath;
  await nextTick();
  scrollPathIntoView(dirPath);
}

function scrollPathIntoView(path: string) {
  const escaped = typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(path) : path;
  const el = treeScrollRef.value?.querySelector(`[data-tree-path="${escaped}"]`);
  if (el && 'scrollIntoView' in el) {
    (el as HTMLElement).scrollIntoView({ block: 'nearest' });
  }
}

async function handleTreeRowClick(node: VisibleTreeNode, event: MouseEvent) {
  if (event.ctrlKey || event.metaKey) {
    selectionMode.value = true;
    toggleSelection(node.path, !selectedPaths.value.includes(node.path));
    return;
  }
  focusedPath.value = node.path;
  if (node.isDirectory) {
    if (isSearchActive.value) {
      await revealDirectoryInTree(node.path);
      return;
    }
    await toggleTreeNode(node);
    return;
  }
  if (!activeScope.value) return;
  await openFilePath(node.path, activeScope.value.id);
}

function handleTreeKeydown(event: KeyboardEvent) {
  const nodes = displayTreeNodes.value;
  if (!nodes.length) return;
  const activeKey = focusedPath.value || previewPath.value;
  const currentIdx = nodes.findIndex(n => n.path === activeKey);

  if (event.key === 'ArrowDown') {
    event.preventDefault();
    const next = nodes[Math.min(nodes.length - 1, currentIdx + 1)];
    if (next) {
      focusedPath.value = next.path;
      scrollPathIntoView(next.path);
    }
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    const prev = nodes[Math.max(0, currentIdx <= 0 ? 0 : currentIdx - 1)];
    if (prev) {
      focusedPath.value = prev.path;
      scrollPathIntoView(prev.path);
    }
  } else if (event.key === 'ArrowRight') {
    const cur = currentIdx >= 0 ? nodes[currentIdx] : null;
    if (cur?.isDirectory && !cur.expanded) {
      event.preventDefault();
      void toggleTreeNode(cur);
    }
  } else if (event.key === 'ArrowLeft') {
    const cur = currentIdx >= 0 ? nodes[currentIdx] : null;
    if (!cur) return;
    event.preventDefault();
    if (cur.isDirectory && cur.expanded) {
      void toggleTreeNode(cur);
    } else {
      const parent = parentDirectoryPath(cur.path);
      if (parent && treeNodeMap.value[parent]) {
        focusedPath.value = parent;
        scrollPathIntoView(parent);
      }
    }
  } else if (event.key === 'Enter') {
    const cur = currentIdx >= 0 ? nodes[currentIdx] : null;
    if (!cur) return;
    event.preventDefault();
    if (cur.isDirectory) {
      void toggleTreeNode(cur);
    } else if (activeScope.value) {
      void openFilePath(cur.path, activeScope.value.id);
    }
  }
}

function clearPreviewState() {
  previewRequestToken += 1;
  previewPath.value = '';
  previewMode.value = 'file';
  previewResult.value = null;
  previewLoading.value = false;
  previewError.value = '';
  previewFallbackText.value = '';
  diffResult.value = null;
  diffLoading.value = false;
  diffError.value = '';
  mobilePreviewVisible.value = false;
  imagePreviewVisible.value = false;
}

async function loadPreviewAndDiff(
  path: string,
  scopeId: string,
  options?: { preserveMode?: boolean }
) {
  const requestToken = ++previewRequestToken;
  previewPath.value = path;
  if (!options?.preserveMode) {
    previewMode.value = 'file';
  }
  previewLoading.value = true;
  previewError.value = '';
  previewFallbackText.value = '';
  diffResult.value = null;
  diffError.value = '';
  const entry = treeNodeMap.value[path]?.entry;
  const shouldFetchDiff = shouldRequestFileDiff(entry);
  diffLoading.value = shouldFetchDiff;

  const previewTask = (async () => {
    try {
      const result = await fileManagerApi.preview(props.projectId, scopeId, path);
      if (requestToken !== previewRequestToken) return;
      previewResult.value = result;
      if (
        result.previewKind === 'binary' &&
        result.entry.size > 0 &&
        result.entry.size <= 64 * 1024
      ) {
        try {
          const response = await fetch(result.inlineUrl);
          if (response.ok && requestToken === previewRequestToken) {
            previewFallbackText.value = await response.text();
          }
        } catch {
          previewFallbackText.value = '';
        }
      }
    } catch (error) {
      if (requestToken !== previewRequestToken) return;
      previewResult.value = null;
      previewError.value = error instanceof Error ? error.message : t('common.error');
    } finally {
      if (requestToken === previewRequestToken) {
        previewLoading.value = false;
      }
    }
  })();

  const diffTask = shouldFetchDiff
    ? (async () => {
        try {
          const result = await fileManagerApi.diff(props.projectId, scopeId, path);
          if (requestToken !== previewRequestToken) return;
          diffResult.value = result;
        } catch (error) {
          if (requestToken !== previewRequestToken) return;
          diffError.value = error instanceof Error ? error.message : t('common.error');
        } finally {
          if (requestToken === previewRequestToken) {
            diffLoading.value = false;
          }
        }
      })()
    : Promise.resolve();

  await Promise.all([previewTask, diffTask]);
}

async function openFilePath(path: string, scopeId: string) {
  if (!scopeId || !path) return;
  if (useMobilePreview.value) {
    mobilePreviewVisible.value = true;
  }
  const scopeChanged = activeScope.value?.id !== scopeId;
  if (scopeChanged) {
    treeNodeMap.value = {};
    treeRoots.value = [];
    clearSearchState();
    await ensureRootLoaded({ scopeId });
  } else if (treeRoots.value.length === 0) {
    await ensureRootLoaded({ scopeId });
  }
  const parentDir = parentDirectoryPath(path);
  if (parentDir && !isSearchActive.value) {
    await revealDirectoryInTree(parentDir);
  }
  focusedPath.value = path;
  await loadPreviewAndDiff(path, scopeId);
  await nextTick();
  scrollPathIntoView(path);
}

async function openLinkedFile(path: string) {
  if (activeScope.value) {
    await openFilePath(path, activeScope.value.id);
  }
}

async function openRequestedFile(request: FileManagerOpenRequest) {
  selectedPaths.value = [];
  if (!request.path) {
    await handleScopeChange(request.scopeId);
    return;
  }
  await openFilePath(request.path, request.scopeId);
}

async function handlePreviewModeChange(mode: FilePreviewMode) {
  previewMode.value = mode;
  if (mode === 'diff' && !diffResult.value && !diffLoading.value && previewPath.value && activeScope.value) {
    diffLoading.value = true;
    diffError.value = '';
    try {
      diffResult.value = await fileManagerApi.diff(
        props.projectId,
        activeScope.value.id,
        previewPath.value
      );
    } catch (error) {
      diffError.value = error instanceof Error ? error.message : t('common.error');
    } finally {
      diffLoading.value = false;
    }
  }
}

async function handleSaveFileContent(content: string) {
  if (!activeScope.value || !previewPath.value || savingFile.value) return;
  savingFile.value = true;
  try {
    const updated = await fileManagerApi.writeContent(
      props.projectId,
      activeScope.value.id,
      previewPath.value,
      content
    );
    previewResult.value = updated;
    const node = treeNodeMap.value[previewPath.value];
    if (node) {
      node.entry = { ...node.entry, size: updated.entry.size, modifiedAt: updated.entry.modifiedAt };
    }
    void loadDirectoryStatuses(activeScope.value.id, parentDirectoryPath(previewPath.value));
    diffResult.value = null;
    message.success(t('fileManager.saveSuccess'));
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  } finally {
    savingFile.value = false;
  }
}

// Context menu
function openRowContextMenu(node: VisibleTreeNode, event: MouseEvent) {
  focusedPath.value = node.path;
  contextMenuNode.value = node;
  contextMenuX.value = event.clientX;
  contextMenuY.value = event.clientY;
  contextMenuVisible.value = true;
}

function openBackgroundContextMenu(event: MouseEvent) {
  contextMenuNode.value = null;
  contextMenuX.value = event.clientX;
  contextMenuY.value = event.clientY;
  contextMenuVisible.value = true;
}

async function handleContextMenuSelect(key: string) {
  contextMenuVisible.value = false;
  const node = contextMenuNode.value;
  const targetDir = node ? (node.isDirectory ? node.path : parentDirectoryPath(node.path)) : '';

  switch (key) {
    case 'new-file':
      openCreateFileDialog(targetDir);
      break;
    case 'new-folder':
      openCreateDirectoryDialog(targetDir);
      break;
    case 'upload':
      openFilePicker(targetDir);
      break;
    case 'refresh':
      await handleRefresh();
      break;
    case 'copy-path':
      if (node) {
        try {
          await navigator.clipboard.writeText(node.path);
          message.success(t('common.copied'));
        } catch {}
      }
      break;
    case 'download':
      if (node && activeScope.value) {
        await fileManagerStore.enqueueDownloads(props.projectId, activeScope.value.id, '', [
          node.entry,
        ]);
      }
      break;
    case 'rename':
      if (node) openRenameDialog(node.entry);
      break;
    case 'copy':
      if (node) openCopyDialog([node.entry]);
      break;
    case 'move':
      if (node) openMoveDialog([node.entry]);
      break;
    case 'delete':
      if (node) confirmDeleteEntries([node.entry]);
      break;
  }
}

// Search
function clearSearchState() {
  searchRequestToken += 1;
  searchResult.value = null;
  searchErrorMessage.value = '';
  searchLoading.value = false;
  if (searchDebounceTimer) {
    clearTimeout(searchDebounceTimer);
    searchDebounceTimer = null;
  }
}

async function runSearch() {
  const keyword = searchKeyword.value.trim();
  if (!keyword || !activeScope.value) {
    clearSearchState();
    return;
  }
  const requestToken = ++searchRequestToken;
  searchLoading.value = true;
  searchErrorMessage.value = '';
  try {
    const result = await fileManagerApi.search(
      props.projectId,
      activeScope.value.id,
      '',
      keyword,
      searchUseRegex.value
    );
    if (requestToken !== searchRequestToken) return;
    searchResult.value = result;
  } catch (error) {
    if (requestToken !== searchRequestToken) return;
    searchResult.value = null;
    searchErrorMessage.value = error instanceof Error ? error.message : t('common.error');
  } finally {
    if (requestToken === searchRequestToken) {
      searchLoading.value = false;
    }
  }
}

function scheduleSearch() {
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
  if (!searchKeyword.value.trim()) {
    clearSearchState();
    return;
  }
  searchDebounceTimer = setTimeout(() => {
    searchDebounceTimer = null;
    void runSearch();
  }, SEARCH_DEBOUNCE_MS);
}

// File CRUD dialogs
function promptForText(
  title: string,
  placeholder: string,
  initialValue = '',
  onConfirm?: (value: string) => Promise<void> | void
) {
  const inputValue = ref(initialValue);
  dialog.create({
    title,
    content: () =>
      h(NInput, {
        value: inputValue.value,
        autofocus: true,
        placeholder,
        'onUpdate:value': (value: string) => {
          inputValue.value = value;
        },
      }),
    positiveText: t('common.confirm'),
    negativeText: t('common.cancel'),
    showIcon: false,
    onPositiveClick: async () => {
      const value = inputValue.value.trim();
      if (!value) {
        message.warning(t('fileManager.inputRequired'));
        return false;
      }
      try {
        await onConfirm?.(value);
        return true;
      } catch (error) {
        message.error(error instanceof Error ? error.message : t('common.error'));
        return false;
      }
    },
  });
}

function openCreateFileDialog(parentDir: string) {
  if (!activeScope.value) return;
  const scopeId = activeScope.value.id;
  const label = parentDir
    ? `${t('fileManager.newFile')} (${parentDir})`
    : t('fileManager.newFile');
  promptForText(label, t('fileManager.fileNamePlaceholder'), '', async name => {
    const entry = await fileManagerStore.createFile(props.projectId, scopeId, parentDir, name, '');
    await loadDirectoryIntoTree(scopeId, parentDir);
    if (parentDir && treeNodeMap.value[parentDir]) {
      treeNodeMap.value[parentDir].expanded = true;
    }
    await openFilePath(entry.path, scopeId);
  });
}

function openCreateDirectoryDialog(parentDir: string) {
  if (!activeScope.value) return;
  const scopeId = activeScope.value.id;
  const label = parentDir
    ? `${t('fileManager.newFolder')} (${parentDir})`
    : t('fileManager.newFolder');
  promptForText(label, t('fileManager.folderNamePlaceholder'), '', async name => {
    await fileManagerStore.createDirectory(props.projectId, scopeId, parentDir, name);
    await loadDirectoryIntoTree(scopeId, parentDir);
    if (parentDir && treeNodeMap.value[parentDir]) {
      treeNodeMap.value[parentDir].expanded = true;
    }
    if (isSearchActive.value) void runSearch();
  });
}

function openRenameDialog(entry: FileManagerEntry) {
  if (!activeScope.value) return;
  const scopeId = activeScope.value.id;
  const parentDir = parentDirectoryPath(entry.path);
  promptForText(t('fileManager.rename'), t('fileManager.renamePlaceholder'), entry.name, async newName => {
    await fileManagerStore.renameEntry(props.projectId, scopeId, entry.path, newName);
    selectedPaths.value = [];
    await loadDirectoryIntoTree(scopeId, parentDir);
    if (previewPath.value === entry.path) {
      const nextPath = parentDir ? `${parentDir}/${newName}` : newName;
      await openFilePath(nextPath, scopeId);
    }
    if (isSearchActive.value) void runSearch();
  });
}

function openCopyDialog(entries: FileManagerEntry[]) {
  if (!activeScope.value || entries.length === 0) return;
  const scopeId = activeScope.value.id;
  promptForText(
    t('fileManager.copyTo'),
    t('fileManager.destinationPlaceholder'),
    parentDirectoryPath(entries[0]!.path),
    async destination => {
      const result = await fileManagerStore.copyEntries(
        props.projectId,
        scopeId,
        entries.map(e => e.path),
        destination
      );
      if (result.failed.length > 0) {
        message.warning(result.failed[0]?.message || t('common.warning'));
      } else {
        message.success(t('fileManager.copySuccess'));
      }
      await refreshExpandedDirectories();
      if (isSearchActive.value) void runSearch();
    }
  );
}

function openMoveDialog(entries: FileManagerEntry[]) {
  if (!activeScope.value || entries.length === 0) return;
  const scopeId = activeScope.value.id;
  promptForText(
    t('fileManager.moveTo'),
    t('fileManager.destinationPlaceholder'),
    parentDirectoryPath(entries[0]!.path),
    async destination => {
      const result = await fileManagerStore.moveEntries(
        props.projectId,
        scopeId,
        entries.map(e => e.path),
        destination
      );
      if (result.failed.length > 0) {
        message.warning(result.failed[0]?.message || t('common.warning'));
      } else {
        selectedPaths.value = [];
        message.success(t('fileManager.moveSuccess'));
      }
      await refreshExpandedDirectories();
      if (isSearchActive.value) void runSearch();
    }
  );
}

function confirmDeleteEntries(entries: FileManagerEntry[]) {
  if (!activeScope.value || entries.length === 0) return;
  const scopeId = activeScope.value.id;
  dialog.warning({
    title: t('fileManager.deleteConfirmTitle'),
    content: t('fileManager.deleteConfirmText', { count: entries.length }),
    positiveText: t('common.delete'),
    negativeText: t('common.cancel'),
    onPositiveClick: async () => {
      const paths = entries.map(e => e.path);
      const result = await fileManagerStore.deleteEntries(props.projectId, scopeId, paths);
      selectedPaths.value = selectedPaths.value.filter(p => !paths.includes(p));
      if (paths.includes(previewPath.value)) {
        clearPreviewState();
      }
      if (result.failed.length > 0) {
        message.warning(result.failed[0]?.message || t('common.warning'));
      } else {
        message.success(t('fileManager.deleteSuccess'));
      }
      await refreshExpandedDirectories();
      if (isSearchActive.value) void runSearch();
    },
  });
}

// Uploads & downloads
function openFilePicker(targetDir = '') {
  uploadTargetDirectory.value = targetDir;
  fileInputRef.value?.click();
}

async function queueFiles(files: File[], targetDir: string) {
  if (!activeScope.value) return;
  const uploadable = files.filter(file => file.size > 0);
  if (uploadable.length === 0) return;
  await fileManagerStore.enqueueUploads(props.projectId, activeScope.value.id, targetDir, uploadable);
}

async function handleFileInputChange(event: Event) {
  const target = event.target as HTMLInputElement | null;
  const files = Array.from(target?.files ?? []);
  try {
    await queueFiles(files, uploadTargetDirectory.value);
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  } finally {
    if (target) target.value = '';
  }
}

function handleDragEnter(event: DragEvent) {
  if (!(event.dataTransfer?.files?.length ?? 0)) return;
  dragDepth += 1;
  isDragOver.value = true;
}

function handleDragOver(event: DragEvent) {
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
  isDragOver.value = true;
}

function handleDragLeave() {
  dragDepth = Math.max(0, dragDepth - 1);
  if (dragDepth === 0) isDragOver.value = false;
}

async function handleDrop(event: DragEvent) {
  dragDepth = 0;
  isDragOver.value = false;
  const files = Array.from(event.dataTransfer?.files ?? []);
  if (files.length === 0) return;
  try {
    await queueFiles(files, targetDirectoryForCreation.value);
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

async function handleDownloadSelected() {
  if (!activeScope.value || selectedEntries.value.length === 0) return;
  try {
    await fileManagerStore.enqueueDownloads(
      props.projectId,
      activeScope.value.id,
      '',
      selectedEntries.value
    );
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

async function handleZipDownloadSelected() {
  if (!activeScope.value || selectedEntries.value.length === 0) return;
  try {
    await fileManagerStore.enqueueDownloads(
      props.projectId,
      activeScope.value.id,
      '',
      selectedEntries.value,
      { forceArchive: true }
    );
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

async function downloadPreviewItem() {
  if (!previewResult.value || !activeScope.value) return;
  try {
    await fileManagerStore.enqueueDownloads(props.projectId, activeScope.value.id, '', [
      previewResult.value.entry,
    ]);
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  }
}

// Split pane resizing
function startSidebarResize(event: MouseEvent) {
  event.preventDefault();
  const startX = event.clientX;
  const startWidth = sidebarWidth.value;
  isSidebarResizing.value = true;

  const onMove = (moveEvent: MouseEvent) => {
    const next = Math.min(
      SIDEBAR_MAX_WIDTH,
      Math.max(SIDEBAR_MIN_WIDTH, startWidth + (moveEvent.clientX - startX))
    );
    sidebarWidth.value = next;
  };
  const onUp = () => {
    isSidebarResizing.value = false;
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}

function resetSidebarWidth() {
  sidebarWidth.value = SIDEBAR_DEFAULT_WIDTH;
}

// Format helpers
function formatBytes(value?: number) {
  const bytes = Number(value ?? 0);
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let normalized = bytes;
  let idx = 0;
  while (normalized >= 1024 && idx < units.length - 1) {
    normalized /= 1024;
    idx += 1;
  }
  const digits = normalized >= 100 ? 0 : normalized >= 10 ? 1 : 2;
  return `${normalized.toFixed(digits)} ${units[idx]}`;
}

function formatSpeed(value?: number) {
  return `${formatBytes(value)}/s`;
}

function formatTimestamp(value: string) {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  const hh = String(date.getHours()).padStart(2, '0');
  const mm = String(date.getMinutes()).padStart(2, '0');
  return `${y}-${m}-${d} ${hh}:${mm}`;
}

function buildNodeTooltip(entry: FileManagerEntry) {
  const parts = [entry.path];
  if (entry.kind === 'file') parts.push(formatBytes(entry.size));
  const ts = formatTimestamp(entry.modifiedAt);
  if (ts) parts.push(ts);
  return parts.join(' · ');
}

function buildPreviewMeta(entry: FileManagerEntry) {
  const parts: string[] = [];
  if (entry.kind === 'file') parts.push(formatBytes(entry.size));
  const ts = formatTimestamp(entry.modifiedAt);
  if (ts) parts.push(ts);
  return parts.join(' · ');
}

function formatTransferStatus(task: FileTransferTask) {
  if (task.status === 'running' && task.retryAttempt && task.retryMaxAttempts) {
    return t('fileManager.autoRetryProgress', {
      attempt: task.retryAttempt,
      max: task.retryMaxAttempts,
    });
  }
  return t(`fileManager.transferStatus.${task.status}`);
}

function resolveTransferProgressStatus(task: FileTransferTask) {
  if (task.status === 'failed') return 'error' as const;
  if (task.status === 'completed') return 'success' as const;
  return 'default' as const;
}

function openImagePreviewModal() {
  if (previewResult.value?.previewKind === 'image') {
    imagePreviewVisible.value = true;
  }
}

// Mobile preview history management
function pushMobilePreviewHistoryEntry() {
  if (typeof window === 'undefined' || mobilePreviewHistoryActive.value || !useMobilePreview.value) {
    return;
  }
  const nextState =
    window.history.state && typeof window.history.state === 'object'
      ? { ...window.history.state, [MOBILE_PREVIEW_HISTORY_STATE_KEY]: true }
      : { [MOBILE_PREVIEW_HISTORY_STATE_KEY]: true };
  window.history.pushState(nextState, '', window.location.href);
  mobilePreviewClosingFromHistory.value = false;
  mobilePreviewHistoryActive.value = true;
}

function handleMobilePreviewPopState() {
  if (!mobilePreviewHistoryActive.value) return;
  mobilePreviewClosingFromHistory.value = true;
  mobilePreviewHistoryActive.value = false;
  mobilePreviewVisible.value = false;
  imagePreviewVisible.value = false;
}

function handleMobilePreviewVisibilityChange(show: boolean) {
  if (show) {
    mobilePreviewVisible.value = true;
  } else {
    closeMobilePreview();
  }
}

function closeMobilePreview() {
  if (!mobilePreviewVisible.value && !mobilePreviewHistoryActive.value) return;
  mobilePreviewVisible.value = false;
  if (useMobilePreview.value) imagePreviewVisible.value = false;
}

// Watchers & lifecycle
watch(
  () => [props.projectId, props.isActive, selectedWorktreeId.value] as const,
  async ([projectId, isActive]) => {
    if (!projectId || !isActive) return;
    if (fileManagerStore.getOpenRequest(projectId)) return;
    await ensureRootLoaded();
  },
  { immediate: true }
);

watch(
  () => [props.projectId, props.isActive, fileManagerStore.getOpenRequest(props.projectId)] as const,
  async ([projectId, isActive, request]) => {
    if (!projectId || !isActive || !request) return;
    try {
      await openRequestedFile(request);
    } catch (error) {
      message.error(error instanceof Error ? error.message : t('common.error'));
    } finally {
      fileManagerStore.consumeFileOpenRequest(projectId, request.id);
    }
  },
  { immediate: true }
);

watch(
  () => listResult.value,
  (result: FileManagerListResult | null) => {
    if (result && result.currentPath === '') {
      upsertTreeNodes(result.entries, '');
    }
  }
);

watch(
  () => [normalizedSearch.value, searchUseRegex.value, activeScope.value?.id ?? ''] as const,
  () => {
    scheduleSearch();
  }
);

watch(
  () => useMobilePreview.value,
  useMobile => {
    if (!useMobile) mobilePreviewVisible.value = false;
  }
);

watch(
  () => mobilePreviewVisible.value,
  (visible, wasVisible) => {
    if (visible) {
      pushMobilePreviewHistoryEntry();
      return;
    }
    if (!wasVisible) return;
    if (mobilePreviewClosingFromHistory.value) {
      mobilePreviewClosingFromHistory.value = false;
      return;
    }
    if (
      mobilePreviewHistoryActive.value &&
      typeof window !== 'undefined' &&
      window.history.state?.[MOBILE_PREVIEW_HISTORY_STATE_KEY]
    ) {
      window.history.back();
      return;
    }
    mobilePreviewHistoryActive.value = false;
  }
);

onMounted(() => {
  if (typeof window !== 'undefined') {
    window.addEventListener('popstate', handleMobilePreviewPopState);
  }
});

onBeforeUnmount(() => {
  clearSearchState();
  if (typeof window !== 'undefined') {
    window.removeEventListener('popstate', handleMobilePreviewPopState);
  }
});
</script>

<style scoped>
.file-manager-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--app-surface);
  color: var(--app-text-primary);
}

.file-manager-panel.is-resizing {
  user-select: none;
  cursor: col-resize;
}

.file-manager-workbench {
  display: flex;
  flex: 1;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
}

.explorer-sidebar {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 0 0 auto;
  min-width: 200px;
  max-width: 520px;
  min-height: 0;
  background: var(--app-surface-sunken);
  border-right: 1px solid var(--app-border);
  overflow: hidden;
}

.explorer-sidebar.is-drag-over::after {
  content: attr(data-drop-label);
  position: absolute;
  inset: 8px;
  z-index: 5;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 12px;
  text-align: center;
  border: 2px dashed var(--app-accent);
  border-radius: 10px;
  background: color-mix(in srgb, var(--app-surface-raised) 92%, transparent);
  color: var(--app-accent);
  font-size: 13px;
  font-weight: 600;
  pointer-events: none;
}

.file-upload-input {
  display: none;
}

.explorer-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  height: 40px;
  padding: 0 8px 0 10px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface) 88%, var(--app-surface-sunken) 12%);
  flex-shrink: 0;
}

.explorer-scope-wrap {
  flex: 1;
  min-width: 0;
}

.explorer-scope-select {
  width: 100%;
}

.explorer-scope-title {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--app-text-primary);
}

.explorer-scope-title span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.explorer-scope-icon {
  color: var(--app-text-muted);
  flex-shrink: 0;
}

.explorer-header-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.explorer-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--app-text-secondary);
  cursor: pointer;
  transition:
    background 120ms ease,
    color 120ms ease;
}

.explorer-icon-btn:hover:not(:disabled) {
  background: var(--app-surface-hover);
  color: var(--app-text-primary);
}

.explorer-icon-btn.is-active {
  background: var(--app-accent-soft);
  color: var(--app-accent);
}

.explorer-icon-btn.is-danger:hover:not(:disabled) {
  background: color-mix(in srgb, var(--app-error, #dc2626) 14%, transparent);
  color: var(--app-error, #dc2626);
}

.explorer-icon-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.explorer-icon-btn.is-spinning :deep(.n-icon) {
  animation: explorer-spin 0.9s linear infinite;
}

@keyframes explorer-spin {
  to {
    transform: rotate(360deg);
  }
}

.explorer-search-bar {
  padding: 6px 8px;
  border-bottom: 1px solid color-mix(in srgb, var(--app-border) 75%, transparent);
  flex-shrink: 0;
}

.explorer-search-input {
  width: 100%;
}

.explorer-search-icon {
  color: var(--app-text-muted);
}

.regex-toggle-btn {
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  font-weight: 700;
  line-height: 1;
  padding: 2px 4px;
  cursor: pointer;
}

.regex-toggle-btn:hover {
  color: var(--app-text-primary);
  background: var(--app-surface-hover);
}

.regex-toggle-btn.is-active {
  border-color: color-mix(in srgb, var(--app-accent) 45%, transparent);
  background: var(--app-accent-soft);
  color: var(--app-accent);
}

.explorer-spin {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.explorer-spin :deep(.n-spin-body),
.explorer-spin :deep(.n-spin-container),
.explorer-spin :deep(.n-spin-content) {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.explorer-tree-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 4px 0 12px;
  outline: none;
  scrollbar-width: thin;
}

.explorer-state-box {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 180px;
  padding: 16px;
  text-align: center;
}

.explorer-empty-text {
  color: var(--app-text-muted);
  font-size: 12.5px;
}

.explorer-search-notice {
  margin: 0 8px 4px;
  padding: 4px 8px;
  border-radius: 5px;
  background: color-mix(in srgb, var(--app-warning, #d97706) 12%, transparent);
  color: var(--app-warning, #b45309);
  font-size: 11.5px;
}

.explorer-tree-list {
  display: flex;
  flex-direction: column;
}

.explorer-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 8px 0 8px;
  color: var(--app-text-primary);
  font-size: 13px;
  cursor: pointer;
  user-select: none;
  transition: background 90ms ease;
}

.explorer-row:hover {
  background: color-mix(in srgb, var(--app-surface-hover) 85%, transparent);
}

.explorer-row.is-active {
  background: var(--app-accent-soft);
  color: var(--app-text-primary);
  font-weight: 500;
}

.explorer-row.is-active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 4px;
  bottom: 4px;
  width: 2.5px;
  border-radius: 0 2px 2px 0;
  background: var(--app-accent);
}

.explorer-row.is-selected {
  background: color-mix(in srgb, var(--app-accent) 12%, transparent);
}

.explorer-row.is-hidden-entry .row-name {
  opacity: 0.72;
}

.explorer-row.git-status-modified .row-name,
.explorer-row.git-status-dirty .row-name {
  color: var(--app-warning, #b45309);
}

.explorer-row.git-status-added .row-name,
.explorer-row.git-status-untracked .row-name {
  color: var(--app-change-addition, #15803d);
}

.explorer-row.git-status-deleted .row-name,
.explorer-row.git-status-conflicted .row-name {
  color: var(--app-change-deletion, #dc2626);
}

.explorer-row.git-status-renamed .row-name {
  color: var(--app-info, #0284c7);
}

.row-checkbox {
  display: inline-flex;
  align-items: center;
  margin-right: 2px;
  cursor: pointer;
}

.row-indent-guides {
  display: inline-flex;
  align-self: stretch;
  flex-shrink: 0;
}

.indent-guide {
  width: 14px;
  border-left: 1px solid color-mix(in srgb, var(--app-border) 65%, transparent);
  margin-left: 6px;
}

.row-chevron {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  flex: 0 0 16px;
  color: var(--app-text-muted);
}

.row-chevron.is-placeholder {
  visibility: hidden;
}

.row-label-wrap {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.row-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-search-dir {
  color: var(--app-text-muted);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex-shrink: 1;
}

.row-git-letter {
  font-size: 11px;
  font-weight: 700;
  flex-shrink: 0;
  padding: 0 2px;
}

.row-git-letter.status-modified,
.row-git-letter.status-dirty {
  color: var(--app-warning, #b45309);
}

.row-git-letter.status-added,
.row-git-letter.status-untracked {
  color: var(--app-change-addition, #15803d);
}

.row-git-letter.status-deleted,
.row-git-letter.status-conflicted {
  color: var(--app-change-deletion, #dc2626);
}

.row-git-letter.status-renamed {
  color: var(--app-info, #0284c7);
}

.row-more-btn {
  display: none;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-secondary);
  cursor: pointer;
  flex-shrink: 0;
}

.explorer-row:hover .row-more-btn {
  display: inline-flex;
}

.row-more-btn:hover {
  background: var(--app-surface-raised);
  color: var(--app-text-primary);
}

.explorer-selection-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 36px;
  padding: 0 8px 0 10px;
  border-top: 1px solid var(--app-border);
  background: var(--app-surface-raised);
  flex-shrink: 0;
}

.selection-bar-count {
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text-secondary);
}

.selection-bar-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}

.workbench-resizer {
  width: 4px;
  margin-left: -2px;
  z-index: 3;
  cursor: col-resize;
  background: transparent;
  transition: background 140ms ease;
  flex-shrink: 0;
}

.workbench-resizer:hover,
.workbench-resizer.is-dragging {
  background: color-mix(in srgb, var(--app-accent) 55%, transparent);
}

.explorer-preview-pane {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--app-surface);
}

/* Modals & Transfer Queue */
.file-image-modal {
  width: min(92vw, 1100px);
}

.file-mobile-preview-modal {
  width: 100vw;
  max-width: 100vw;
  margin: 0;
}

.file-mobile-preview-modal :deep(.n-card__content) {
  padding: 0;
}

.file-mobile-preview-surface {
  min-height: min(100vh, 100dvh);
}

.file-image-modal-title {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-image-modal-image {
  display: block;
  width: 100%;
  max-height: 78vh;
  object-fit: contain;
  border-radius: 8px;
  background: var(--app-surface-sunken);
}

.file-transfer-queue {
  flex-shrink: 0;
  border-top: 1px solid var(--app-border);
  background: var(--app-surface-raised);
  padding: 8px 12px;
}

.file-transfer-queue-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
  font-size: 12px;
  font-weight: 600;
}

.file-transfer-items {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 160px;
  overflow: auto;
}

.file-transfer-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-surface);
}

.file-transfer-main {
  flex: 1;
  min-width: 0;
}

.file-transfer-name {
  font-size: 12px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-transfer-meta {
  font-size: 11px;
  color: var(--app-text-muted);
  margin: 2px 0 4px;
}

.file-transfer-actions {
  display: flex;
  gap: 4px;
  flex-shrink: 0;
}

.file-transfer-error {
  margin-top: 4px;
  color: var(--app-error);
  font-size: 11px;
}

@media (max-width: 900px) {
  .explorer-sidebar {
    width: 100% !important;
    max-width: none;
    border-right: none;
  }

  .explorer-row {
    height: 36px;
    padding: 0 12px;
  }

  .row-more-btn {
    display: inline-flex;
  }
}
</style>
