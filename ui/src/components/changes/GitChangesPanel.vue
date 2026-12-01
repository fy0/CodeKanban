<template>
  <div
    class="git-changes-panel"
    :class="{ 'is-mobile-preview': useMobilePreview, 'is-resizing': isSidebarResizing }"
  >
    <div class="git-changes-workbench">
      <!-- Left Source Control Sidebar -->
      <aside
        class="changes-sidebar"
        :style="useMobilePreview ? undefined : { width: `${sidebarWidth}px` }"
      >
        <!-- Row 1: Scope + Stats + View Toggles -->
        <div class="changes-header">
          <div class="changes-scope-wrap">
            <n-select
              v-if="scopes.length > 1"
              size="tiny"
              class="changes-scope-select"
              :value="activeScopeId || null"
              :options="scopeOptions"
              :disabled="panelLoading"
              :consistent-menu-width="false"
              @update:value="handleScopeChange"
            />
            <div v-else class="changes-scope-title">
              <n-icon :size="14" class="changes-scope-icon"><GitBranchOutline /></n-icon>
              <span>{{ activeScope?.label || t('nav.changes') }}</span>
            </div>
          </div>

          <div v-if="visibleEntries.length > 0" class="changes-header-stats">
            <span class="stat-count">{{ visibleEntries.length }}</span>
            <span v-if="totalAdditions !== null && totalAdditions > 0" class="stat-add">
              +{{ totalAdditions }}
            </span>
            <span v-if="totalDeletions !== null && totalDeletions > 0" class="stat-del">
              -{{ totalDeletions }}
            </span>
          </div>

          <div class="changes-header-actions">
            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="changes-icon-btn"
                  :class="{ 'is-active': listViewMode === 'tree' }"
                  :aria-label="listViewMode === 'tree' ? t('gitChanges.flatView') : t('gitChanges.treeView')"
                  @click="toggleListViewMode"
                >
                  <n-icon :size="15">
                    <GitNetworkOutline v-if="listViewMode === 'tree'" />
                    <ListOutline v-else />
                  </n-icon>
                </button>
              </template>
              {{ listViewMode === 'tree' ? t('gitChanges.switchToFlat') : t('gitChanges.switchToTree') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="changes-icon-btn"
                  :class="{ 'is-active': !ignoreUntracked }"
                  :aria-pressed="!ignoreUntracked"
                  :aria-label="t('gitChanges.toggleUntracked')"
                  @click="ignoreUntracked = !ignoreUntracked"
                >
                  <n-icon :size="15"><EyeOutline v-if="!ignoreUntracked" /><EyeOffOutline v-else /></n-icon>
                </button>
              </template>
              {{ ignoreUntracked ? t('gitChanges.showUntracked') : t('gitChanges.ignoreUntracked') }}
            </n-tooltip>

            <n-tooltip placement="bottom" :delay="300">
              <template #trigger>
                <button
                  type="button"
                  class="changes-icon-btn"
                  :class="{ 'is-spinning': panelLoading }"
                  :disabled="panelLoading"
                  :aria-label="t('gitChanges.refresh')"
                  @click="reloadChanges"
                >
                  <n-icon :size="15"><RefreshOutline /></n-icon>
                </button>
              </template>
              {{ t('gitChanges.refresh') }}
            </n-tooltip>
          </div>
        </div>

        <!-- Row 2: Filter Search -->
        <div class="changes-search-bar">
          <n-input
            v-model:value="searchKeyword"
            size="small"
            clearable
            class="changes-search-input"
            :placeholder="t('gitChanges.searchPlaceholder')"
          >
            <template #prefix>
              <n-icon :size="14" class="changes-search-icon"><SearchOutline /></n-icon>
            </template>
          </n-input>
        </div>

        <!-- Compact Inline Banners -->
        <div v-if="pendingChangesUpdate" class="changes-banner is-info">
          <span>{{ t('gitChanges.updateAvailable') }}</span>
          <button type="button" class="changes-banner-btn" @click="reloadChanges">
            {{ t('gitChanges.refresh') }}
          </button>
        </div>
        <div v-if="showGitWarning" class="changes-banner is-warn" :title="t('gitChanges.notGitRepoDetails')">
          <span>{{ t('gitChanges.notGitRepoShort') }}</span>
        </div>
        <div
          v-for="warning in panelWarnings"
          :key="warning.key"
          class="changes-banner"
          :class="warning.type === 'warning' ? 'is-warn' : 'is-info'"
        >
          <span>{{ t(warning.i18nKey, warning.params ?? {}) }}</span>
        </div>

        <!-- Staged / Unstaged Changes List -->
        <n-spin :show="panelLoading && visibleEntries.length === 0" class="changes-list-spin">
          <div class="changes-list-scroll" tabindex="0" @keydown="handleListKeydown">
            <div v-if="panelError" class="changes-empty-state">
              <n-alert type="error" :show-icon="false">{{ panelError }}</n-alert>
            </div>
            <div v-else-if="!gitFeaturesAvailable" class="changes-empty-state">
              <span>{{ t('gitChanges.notGitRepoShort') }}</span>
            </div>
            <div v-else-if="filteredEntries.length === 0 && !panelLoading" class="changes-empty-state">
              <span>{{ emptyDescription }}</span>
            </div>
            <div v-else class="changes-sections">
              <!-- Section: Staged Changes -->
              <div v-if="partitioned.staged.length > 0" class="changes-section">
                <div class="section-header" @click="stagedCollapsed = !stagedCollapsed">
                  <n-icon :size="12" class="section-chevron">
                    <ChevronForwardOutline v-if="stagedCollapsed" />
                    <ChevronDownOutline v-else />
                  </n-icon>
                  <span class="section-title">{{ t('gitChanges.stagedSection') }}</span>
                  <span class="section-count">{{ partitioned.staged.length }}</span>
                  <div v-if="canModifyGit" class="section-actions" @click.stop>
                    <n-tooltip placement="top" :delay="250">
                      <template #trigger>
                        <button
                          type="button"
                          class="row-action-btn"
                          :disabled="gitActionBusy"
                          :aria-label="t('gitChanges.unstageAll')"
                          @click="handleUnstageAll"
                        >
                          <n-icon :size="14"><RemoveOutline /></n-icon>
                        </button>
                      </template>
                      {{ t('gitChanges.unstageAll') }}
                    </n-tooltip>
                  </div>
                </div>

                <div v-if="!stagedCollapsed" class="section-body">
                  <template v-if="listViewMode === 'tree'">
                    <template v-for="node in stagedTreeRows" :key="node.key">
                      <div
                        v-if="node.kind === 'folder'"
                        class="change-folder-row"
                        :style="{ paddingLeft: `${8 + node.depth * 14}px` }"
                        @click="toggleCollapsedDir(node.key)"
                      >
                        <n-icon :size="12" class="folder-chevron">
                          <ChevronForwardOutline v-if="collapsedDirs.has(node.key)" />
                          <ChevronDownOutline v-else />
                        </n-icon>
                        <FileEntryIcon
                          :path="node.path"
                          kind="directory"
                          :expanded="!collapsedDirs.has(node.key)"
                          :size="14"
                        />
                        <span class="folder-name" :title="node.path">{{ node.label }}</span>
                        <span class="folder-count">{{ node.fileCount }}</span>
                      </div>
                      <div
                        v-else-if="node.item"
                        class="change-file-row"
                        :class="[
                          `status-${node.item.entry.status.kind}`,
                          { 'is-active': selectedRowKey === node.item.key },
                        ]"
                        :style="{ paddingLeft: `${22 + node.depth * 14}px` }"
                        :title="node.item.entry.path"
                        @click="selectChangeRow(node.item)"
                      >
                        <FileEntryIcon
                          :path="node.item.entry.path"
                          :preview-kind="node.item.entry.previewKind"
                          :size="14"
                        />
                        <span class="change-file-name">{{ node.item.fileName }}</span>
                        <span class="change-file-tail">
                          <span class="change-file-stats">
                            <span v-if="node.item.entry.statsAvailable && node.item.entry.additions > 0" class="stat-add">
                              +{{ node.item.entry.additions }}
                            </span>
                            <span v-if="node.item.entry.statsAvailable && node.item.entry.deletions > 0" class="stat-del">
                              -{{ node.item.entry.deletions }}
                            </span>
                          </span>
                          <span class="change-status-letter" :class="`status-${node.item.entry.status.kind}`">
                            {{ resolveGitStatusLetter(node.item.entry.status.kind) }}
                          </span>
                        </span>
                        <span class="change-row-hover-actions" @click.stop>
                          <n-tooltip v-if="canModifyGit" placement="top" :delay="250">
                            <template #trigger>
                              <button
                                type="button"
                                class="row-action-btn"
                                :disabled="gitActionBusy"
                                :aria-label="t('gitChanges.unstageFile')"
                                @click="handleUnstageFile(node.item.entry.path)"
                              >
                                <n-icon :size="14"><RemoveOutline /></n-icon>
                              </button>
                            </template>
                            {{ t('gitChanges.unstageFile') }}
                          </n-tooltip>
                          <n-tooltip v-if="node.item.entry.exists" placement="top" :delay="250">
                            <template #trigger>
                              <button
                                type="button"
                                class="row-action-btn"
                                :aria-label="t('gitChanges.openInFiles')"
                                @click="emitOpenInFiles(node.item.entry.path)"
                              >
                                <n-icon :size="13"><FolderOpenOutline /></n-icon>
                              </button>
                            </template>
                            {{ t('gitChanges.openInFiles') }}
                          </n-tooltip>
                        </span>
                      </div>
                    </template>
                  </template>
                  <template v-else>
                    <div
                      v-for="item in partitioned.staged"
                      :key="item.key"
                      class="change-file-row is-flat"
                      :class="[
                        `status-${item.entry.status.kind}`,
                        { 'is-active': selectedRowKey === item.key },
                      ]"
                      :title="item.entry.path"
                      @click="selectChangeRow(item)"
                    >
                      <FileEntryIcon
                        :path="item.entry.path"
                        :preview-kind="item.entry.previewKind"
                        :size="14"
                      />
                      <span class="change-flat-label">
                        <span class="change-file-name">{{ item.fileName }}</span>
                        <span v-if="item.dirPath" class="change-file-dir">{{ item.dirPath }}</span>
                      </span>
                      <span class="change-file-tail">
                        <span class="change-file-stats">
                          <span v-if="item.entry.statsAvailable && item.entry.additions > 0" class="stat-add">
                            +{{ item.entry.additions }}
                          </span>
                          <span v-if="item.entry.statsAvailable && item.entry.deletions > 0" class="stat-del">
                            -{{ item.entry.deletions }}
                          </span>
                        </span>
                        <span class="change-status-letter" :class="`status-${item.entry.status.kind}`">
                          {{ resolveGitStatusLetter(item.entry.status.kind) }}
                        </span>
                      </span>
                      <span class="change-row-hover-actions" @click.stop>
                        <n-tooltip v-if="canModifyGit" placement="top" :delay="250">
                          <template #trigger>
                            <button
                              type="button"
                              class="row-action-btn"
                              :disabled="gitActionBusy"
                              :aria-label="t('gitChanges.unstageFile')"
                              @click="handleUnstageFile(item.entry.path)"
                            >
                              <n-icon :size="14"><RemoveOutline /></n-icon>
                            </button>
                          </template>
                          {{ t('gitChanges.unstageFile') }}
                        </n-tooltip>
                        <n-tooltip v-if="item.entry.exists" placement="top" :delay="250">
                          <template #trigger>
                            <button
                              type="button"
                              class="row-action-btn"
                              :aria-label="t('gitChanges.openInFiles')"
                              @click="emitOpenInFiles(item.entry.path)"
                            >
                              <n-icon :size="13"><FolderOpenOutline /></n-icon>
                            </button>
                          </template>
                          {{ t('gitChanges.openInFiles') }}
                        </n-tooltip>
                      </span>
                    </div>
                  </template>
                </div>
              </div>

              <!-- Section: Working Tree Changes (Unstaged / Untracked) -->
              <div v-if="partitioned.unstaged.length > 0" class="changes-section">
                <div class="section-header" @click="unstagedCollapsed = !unstagedCollapsed">
                  <n-icon :size="12" class="section-chevron">
                    <ChevronForwardOutline v-if="unstagedCollapsed" />
                    <ChevronDownOutline v-else />
                  </n-icon>
                  <span class="section-title">{{
                    partitioned.staged.length > 0
                      ? t('gitChanges.unstagedSection')
                      : t('gitChanges.changesSection')
                  }}</span>
                  <span class="section-count">{{ partitioned.unstaged.length }}</span>
                  <div v-if="canModifyGit" class="section-actions" @click.stop>
                    <n-tooltip placement="top" :delay="250">
                      <template #trigger>
                        <button
                          type="button"
                          class="row-action-btn"
                          :disabled="gitActionBusy"
                          :aria-label="t('gitChanges.stageAll')"
                          @click="handleStageAll"
                        >
                          <n-icon :size="14"><AddOutline /></n-icon>
                        </button>
                      </template>
                      {{ t('gitChanges.stageAll') }}
                    </n-tooltip>
                  </div>
                </div>

                <div v-if="!unstagedCollapsed" class="section-body">
                  <template v-if="listViewMode === 'tree'">
                    <template v-for="node in unstagedTreeRows" :key="node.key">
                      <div
                        v-if="node.kind === 'folder'"
                        class="change-folder-row"
                        :style="{ paddingLeft: `${8 + node.depth * 14}px` }"
                        @click="toggleCollapsedDir(node.key)"
                      >
                        <n-icon :size="12" class="folder-chevron">
                          <ChevronForwardOutline v-if="collapsedDirs.has(node.key)" />
                          <ChevronDownOutline v-else />
                        </n-icon>
                        <FileEntryIcon
                          :path="node.path"
                          kind="directory"
                          :expanded="!collapsedDirs.has(node.key)"
                          :size="14"
                        />
                        <span class="folder-name" :title="node.path">{{ node.label }}</span>
                        <span class="folder-count">{{ node.fileCount }}</span>
                      </div>
                      <div
                        v-else-if="node.item"
                        class="change-file-row"
                        :class="[
                          `status-${node.item.entry.status.kind}`,
                          { 'is-active': selectedRowKey === node.item.key },
                        ]"
                        :style="{ paddingLeft: `${22 + node.depth * 14}px` }"
                        :title="node.item.entry.path"
                        @click="selectChangeRow(node.item)"
                      >
                        <FileEntryIcon
                          :path="node.item.entry.path"
                          :preview-kind="node.item.entry.previewKind"
                          :size="14"
                        />
                        <span class="change-file-name">{{ node.item.fileName }}</span>
                        <span class="change-file-tail">
                          <span class="change-file-stats">
                            <span v-if="node.item.entry.statsAvailable && node.item.entry.additions > 0" class="stat-add">
                              +{{ node.item.entry.additions }}
                            </span>
                            <span v-if="node.item.entry.statsAvailable && node.item.entry.deletions > 0" class="stat-del">
                              -{{ node.item.entry.deletions }}
                            </span>
                          </span>
                          <span class="change-status-letter" :class="`status-${node.item.entry.status.kind}`">
                            {{ resolveGitStatusLetter(node.item.entry.status.kind) }}
                          </span>
                        </span>
                        <span class="change-row-hover-actions" @click.stop>
                          <n-tooltip v-if="canModifyGit" placement="top" :delay="250">
                            <template #trigger>
                              <button
                                type="button"
                                class="row-action-btn is-danger"
                                :disabled="gitActionBusy"
                                :aria-label="t('gitChanges.discardFile')"
                                @click="confirmDiscardFile(node.item.entry)"
                              >
                                <n-icon :size="13"><ArrowUndoOutline /></n-icon>
                              </button>
                            </template>
                            {{ t('gitChanges.discardFile') }}
                          </n-tooltip>
                          <n-tooltip v-if="canModifyGit" placement="top" :delay="250">
                            <template #trigger>
                              <button
                                type="button"
                                class="row-action-btn"
                                :disabled="gitActionBusy"
                                :aria-label="t('gitChanges.stageFile')"
                                @click="handleStageFile(node.item.entry.path)"
                              >
                                <n-icon :size="14"><AddOutline /></n-icon>
                              </button>
                            </template>
                            {{ t('gitChanges.stageFile') }}
                          </n-tooltip>
                          <n-tooltip v-if="node.item.entry.exists" placement="top" :delay="250">
                            <template #trigger>
                              <button
                                type="button"
                                class="row-action-btn"
                                :aria-label="t('gitChanges.openInFiles')"
                                @click="emitOpenInFiles(node.item.entry.path)"
                              >
                                <n-icon :size="13"><FolderOpenOutline /></n-icon>
                              </button>
                            </template>
                            {{ t('gitChanges.openInFiles') }}
                          </n-tooltip>
                        </span>
                      </div>
                    </template>
                  </template>
                  <template v-else>
                    <div
                      v-for="item in partitioned.unstaged"
                      :key="item.key"
                      class="change-file-row is-flat"
                      :class="[
                        `status-${item.entry.status.kind}`,
                        { 'is-active': selectedRowKey === item.key },
                      ]"
                      :title="item.entry.path"
                      @click="selectChangeRow(item)"
                    >
                      <FileEntryIcon
                        :path="item.entry.path"
                        :preview-kind="item.entry.previewKind"
                        :size="14"
                      />
                      <span class="change-flat-label">
                        <span class="change-file-name">{{ item.fileName }}</span>
                        <span v-if="item.dirPath" class="change-file-dir">{{ item.dirPath }}</span>
                      </span>
                      <span class="change-file-tail">
                        <span class="change-file-stats">
                          <span v-if="item.entry.statsAvailable && item.entry.additions > 0" class="stat-add">
                            +{{ item.entry.additions }}
                          </span>
                          <span v-if="item.entry.statsAvailable && item.entry.deletions > 0" class="stat-del">
                            -{{ item.entry.deletions }}
                          </span>
                        </span>
                        <span class="change-status-letter" :class="`status-${item.entry.status.kind}`">
                          {{ resolveGitStatusLetter(item.entry.status.kind) }}
                        </span>
                      </span>
                      <span class="change-row-hover-actions" @click.stop>
                        <n-tooltip v-if="canModifyGit" placement="top" :delay="250">
                          <template #trigger>
                            <button
                              type="button"
                              class="row-action-btn is-danger"
                              :disabled="gitActionBusy"
                              :aria-label="t('gitChanges.discardFile')"
                              @click="confirmDiscardFile(item.entry)"
                            >
                              <n-icon :size="13"><ArrowUndoOutline /></n-icon>
                            </button>
                          </template>
                          {{ t('gitChanges.discardFile') }}
                        </n-tooltip>
                        <n-tooltip v-if="canModifyGit" placement="top" :delay="250">
                          <template #trigger>
                            <button
                              type="button"
                              class="row-action-btn"
                              :disabled="gitActionBusy"
                              :aria-label="t('gitChanges.stageFile')"
                              @click="handleStageFile(item.entry.path)"
                            >
                              <n-icon :size="14"><AddOutline /></n-icon>
                            </button>
                          </template>
                          {{ t('gitChanges.stageFile') }}
                        </n-tooltip>
                        <n-tooltip v-if="item.entry.exists" placement="top" :delay="250">
                          <template #trigger>
                            <button
                              type="button"
                              class="row-action-btn"
                              :aria-label="t('gitChanges.openInFiles')"
                              @click="emitOpenInFiles(item.entry.path)"
                            >
                              <n-icon :size="13"><FolderOpenOutline /></n-icon>
                            </button>
                          </template>
                          {{ t('gitChanges.openInFiles') }}
                        </n-tooltip>
                      </span>
                    </div>
                  </template>
                </div>
              </div>
            </div>
          </div>
        </n-spin>

        <!-- Quick Commit Composer -->
        <div v-if="canModifyGit && visibleEntries.length > 0" class="changes-commit-box">
          <n-input
            v-model:value="commitMessage"
            type="textarea"
            size="small"
            :autosize="{ minRows: 2, maxRows: 4 }"
            :placeholder="t('gitChanges.commitPlaceholder')"
            :disabled="committing"
            @keydown="handleCommitKeydown"
          />
          <div class="changes-commit-footer">
            <n-checkbox v-model:checked="commitNoGpgSign" size="small">
              {{ t('gitChanges.noGpgSign') }}
            </n-checkbox>
            <n-button
              size="small"
              type="primary"
              :loading="committing"
              :disabled="!commitMessage.trim() || gitActionBusy"
              @click="handleCommit"
            >
              {{ commitButtonLabel }}
            </n-button>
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

      <!-- Right Structured Diff Preview -->
      <section v-if="!useMobilePreview" class="changes-preview-pane">
        <FilePreviewSurface
          :preview-result="previewResult"
          :preview-loading="previewLoading"
          :preview-error="previewError"
          :preview-fallback-text="previewFallbackText"
          :rendered-markdown="renderedMarkdown"
          :preview-meta="previewMetaText"
          :empty-label="t('gitChanges.previewEmpty')"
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
          :fallback-title="selectedChange?.name || t('gitChanges.previewTitle')"
          :file-path="selectedChange?.path || ''"
          :status-kind="selectedChange?.status.kind"
          :status-letter="selectedChange ? resolveGitStatusLetter(selectedChange.status.kind) : ''"
          :status-title="selectedChange ? formatStatusLabel(selectedChange.status) : ''"
          :diff-additions="selectedChange?.additions ?? 0"
          :diff-deletions="selectedChange?.deletions ?? 0"
          :diff-stats-available="Boolean(selectedChange?.statsAvailable)"
          :show-open-in-files="Boolean(selectedChange?.exists)"
          :show-navigation="orderedRows.length > 1"
          :can-navigate-prev="selectedRowIndex > 0"
          :can-navigate-next="selectedRowIndex >= 0 && selectedRowIndex < orderedRows.length - 1"
          @mode-change="handlePreviewModeChange"
          @download="downloadSelectedFile"
          @open-in-files="emitOpenInFiles"
          @navigate-prev="navigateRelative(-1)"
          @navigate-next="navigateRelative(1)"
        />
      </section>
    </div>

    <!-- Mobile Fullscreen Diff Modal -->
    <n-modal
      :show="mobilePreviewVisible"
      class="git-changes-mobile-preview-modal"
      :closable="false"
      :mask-closable="false"
      @update:show="handleMobilePreviewVisibilityChange"
    >
      <div class="git-changes-mobile-preview-surface">
        <FilePreviewSurface
          :preview-result="previewResult"
          :preview-loading="previewLoading"
          :preview-error="previewError"
          :preview-fallback-text="previewFallbackText"
          :rendered-markdown="renderedMarkdown"
          :preview-meta="previewMetaText"
          :empty-label="t('gitChanges.previewEmpty')"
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
          :back-label="t('common.back')"
          :fallback-title="selectedChange?.name || t('gitChanges.previewTitle')"
          :file-path="selectedChange?.path || ''"
          :status-kind="selectedChange?.status.kind"
          :status-letter="selectedChange ? resolveGitStatusLetter(selectedChange.status.kind) : ''"
          :diff-additions="selectedChange?.additions ?? 0"
          :diff-deletions="selectedChange?.deletions ?? 0"
          :diff-stats-available="Boolean(selectedChange?.statsAvailable)"
          :mobile="true"
          :show-back-button="true"
          :show-open-in-files="Boolean(selectedChange?.exists)"
          @close="closeMobilePreview"
          @mode-change="handlePreviewModeChange"
          @download="downloadSelectedFile"
          @open-in-files="emitOpenInFiles"
        />
      </div>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useStorage } from '@vueuse/core';
import { useDialog, useMessage } from 'naive-ui';
import {
  AddOutline,
  ArrowUndoOutline,
  ChevronDownOutline,
  ChevronForwardOutline,
  EyeOffOutline,
  EyeOutline,
  FolderOpenOutline,
  GitBranchOutline,
  GitNetworkOutline,
  ListOutline,
  RefreshOutline,
  RemoveOutline,
  SearchOutline,
} from '@vicons/ionicons5';
import { storeToRefs } from 'pinia';

import FileEntryIcon from '@/components/files/FileEntryIcon.vue';
import FilePreviewSurface from '@/components/files/FilePreviewSurface.vue';
import {
  hasPendingGitChangesUpdate,
  resolveGitChangeSelectionAfterLoad,
  resolveRetainedGitChangeEntry,
} from '@/components/changes/gitChangesBehavior';
import { createGitChangesLoadController } from '@/components/changes/gitChangesLoadController';
import { AdaptiveGitRefreshLoop } from '@/components/changes/adaptiveGitRefresh';
import {
  buildGitChangesBadgeSummary,
  chooseGitChangesScope,
  GIT_CHANGES_IGNORE_UNTRACKED_DEFAULT,
  GIT_CHANGES_IGNORE_UNTRACKED_STORAGE_KEY,
  orderGitChangesEntries,
  summarizeGitChangesEntries,
  type GitChangesBadgeSummary,
} from '@/components/changes/gitChangesSummary';
import {
  buildGitChangesProbeOptions,
  buildGitChangesRequestOptions,
  formatGitChangeStat,
  getGitChangesWarnings,
} from '@/components/changes/gitChangesSupport';
import {
  buildGitChangesTree,
  flattenGitChangesTree,
  partitionGitChanges,
  type GitChangeRowItem,
  type GitChangeSectionKey,
} from '@/components/changes/gitChangesTree';
import {
  resolveDiffUnavailableReasonKey,
  resolveGitStatusLetter,
  type FilePreviewMode,
} from '@/components/files/fileManagerDiff';
import { useLocale } from '@/composables/useLocale';
import { useResponsive } from '@/composables/useResponsive';
import { useProjectStore } from '@/stores/project';
import { fileManagerApi } from '@/api/fileManager';
import { renderMarkdown } from '@/utils/markdown';
import { gitOperationAvailable } from '@/utils/projectGitCapability';
import type {
  FileManagerChangeEntry,
  FileManagerChangesResult,
  FileManagerDiffResult,
  FileManagerDiffTarget,
  FileManagerPreviewResult,
  FileManagerScope,
} from '@/types/fileManager';

const props = withDefaults(
  defineProps<{
    projectId: string;
    isActive?: boolean;
  }>(),
  {
    isActive: true,
  }
);

const emit = defineEmits<{
  'summary-change': [summary: GitChangesBadgeSummary | null];
  'open-in-files': [payload: { scopeId: string; path: string }];
}>();

const { t } = useLocale();
const message = useMessage();
const dialog = useDialog();
const projectStore = useProjectStore();
const { selectedWorktreeId } = storeToRefs(projectStore);
const { windowWidth } = useResponsive();

const MOBILE_PREVIEW_MAX_WIDTH = 900;
const MOBILE_PREVIEW_HISTORY_STATE_KEY = '__codekanbanGitChangesPreview';
const SIDEBAR_MIN_WIDTH = 220;
const SIDEBAR_MAX_WIDTH = 540;
const SIDEBAR_DEFAULT_WIDTH = 320;

const sidebarWidth = useStorage<number>('codekanban-changes-sidebar-width', SIDEBAR_DEFAULT_WIDTH);
const listViewMode = useStorage<'tree' | 'flat'>('codekanban-changes-view-mode', 'tree');
const commitNoGpgSign = useStorage<boolean>('codekanban-changes-no-gpg-sign', false);
const ignoreUntracked = useStorage<boolean>(
  GIT_CHANGES_IGNORE_UNTRACKED_STORAGE_KEY,
  GIT_CHANGES_IGNORE_UNTRACKED_DEFAULT
);

const isSidebarResizing = ref(false);
const scopes = ref<FileManagerScope[]>([]);
const activeScopeId = ref('');
const changesResult = ref<FileManagerChangesResult | null>(null);
const panelLoading = ref(false);
const panelError = ref('');
const searchKeyword = ref('');

const selectedChangePath = ref('');
const selectedSection = ref<GitChangeSectionKey>('unstaged');
const stagedCollapsed = ref(false);
const unstagedCollapsed = ref(false);
const collapsedDirs = ref<Set<string>>(new Set());

const previewMode = ref<FilePreviewMode>('diff');
const previewResult = ref<FileManagerPreviewResult | null>(null);
const previewLoading = ref(false);
const previewError = ref('');
const previewFallbackText = ref('');
const mobilePreviewVisible = ref(false);
const mobilePreviewHistoryActive = ref(false);
const mobilePreviewClosingFromHistory = ref(false);
const diffLoading = ref(false);
const diffError = ref('');
const diffResult = ref<FileManagerDiffResult | null>(null);
const pendingChangesUpdate = ref(false);
const gitActionBusy = ref(false);
const commitMessage = ref('');
const committing = ref(false);

let previewRequestToken = 0;
const changesLoadController = createGitChangesLoadController();
const changesUpdateCheckController = createGitChangesLoadController();

const gitFeaturesAvailable = computed(() =>
  gitOperationAvailable(projectStore.gitCapabilities, 'status', selectedWorktreeId.value)
);
const canModifyGit = computed(() =>
  gitOperationAvailable(projectStore.gitCapabilities, 'commit', selectedWorktreeId.value)
);
const showGitWarning = computed(
  () => Boolean(projectStore.currentProject) && !projectStore.loading && !gitFeaturesAvailable.value
);
const activeScope = computed(
  () => scopes.value.find(scope => scope.id === activeScopeId.value) ?? null
);
const scopeOptions = computed(() =>
  scopes.value.map(scope => ({
    label: scope.label,
    value: scope.id,
  }))
);

const normalizedSearch = computed(() => searchKeyword.value.trim().toLowerCase());
const useMobilePreview = computed(() => windowWidth.value <= MOBILE_PREVIEW_MAX_WIDTH);
const visibleEntries = computed(() =>
  orderGitChangesEntries(changesResult.value?.entries ?? [], ignoreUntracked.value)
);
const filteredEntries = computed(() => {
  const keyword = normalizedSearch.value;
  if (!keyword) return visibleEntries.value;
  return visibleEntries.value.filter(entry => entry.path.toLowerCase().includes(keyword));
});

const partitioned = computed(() => partitionGitChanges(filteredEntries.value));
const stagedTreeRows = computed(() =>
  flattenGitChangesTree(buildGitChangesTree(partitioned.value.staged, 'staged'), collapsedDirs.value)
);
const unstagedTreeRows = computed(() =>
  flattenGitChangesTree(
    buildGitChangesTree(partitioned.value.unstaged, 'unstaged'),
    collapsedDirs.value
  )
);

const orderedRows = computed<GitChangeRowItem[]>(() => [
  ...partitioned.value.staged,
  ...partitioned.value.unstaged,
]);

const selectedRowKey = computed(() =>
  selectedChangePath.value ? `${selectedSection.value}:${selectedChangePath.value}` : ''
);
const selectedRowIndex = computed(() =>
  orderedRows.value.findIndex(item => item.key === selectedRowKey.value)
);
const selectedChange = computed(
  () =>
    orderedRows.value.find(item => item.key === selectedRowKey.value)?.entry ??
    filteredEntries.value.find(entry => entry.path === selectedChangePath.value) ??
    null
);

const renderedMarkdown = computed(() =>
  previewResult.value?.previewKind === 'markdown'
    ? renderMarkdown(previewResult.value.textContent ?? '')
    : ''
);
const showDiffToggle = computed(() => Boolean(selectedChange.value?.exists && previewResult.value));
const diffUnavailableText = computed(() =>
  t(resolveDiffUnavailableReasonKey(diffResult.value?.reason))
);
const previewMetaText = computed(() => buildPreviewMeta(selectedChange.value));
const emptyDescription = computed(() =>
  normalizedSearch.value ? t('gitChanges.emptySearch') : t('gitChanges.empty')
);
const panelWarnings = computed(() => getGitChangesWarnings(changesResult.value));
const visibleSummary = computed(() =>
  summarizeGitChangesEntries(changesResult.value?.entries ?? [], ignoreUntracked.value)
);
const totalAdditions = computed(() =>
  !changesResult.value
    ? 0
    : changesResult.value.statsComplete
      ? visibleSummary.value.additions
      : null
);
const totalDeletions = computed(() =>
  !changesResult.value
    ? 0
    : changesResult.value.statsComplete
      ? visibleSummary.value.deletions
      : null
);

const commitButtonLabel = computed(() => {
  const stagedCount = partitioned.value.staged.length;
  if (stagedCount > 0) {
    return t('gitChanges.commitStaged', { count: stagedCount });
  }
  return t('gitChanges.commitAll', { count: visibleEntries.value.length });
});

const gitRefreshLoop = new AdaptiveGitRefreshLoop({
  mode: 'foreground',
  enabled: () =>
    Boolean(props.isActive && gitFeaturesAvailable.value && props.projectId && activeScopeId.value),
  refresh: async () => ({ changed: await checkForChangesUpdate() }),
});

function toggleListViewMode() {
  listViewMode.value = listViewMode.value === 'tree' ? 'flat' : 'tree';
}

function toggleCollapsedDir(key: string) {
  const next = new Set(collapsedDirs.value);
  if (next.has(key)) next.delete(key);
  else next.add(key);
  collapsedDirs.value = next;
}

function chooseScope(
  scopeList: FileManagerScope[],
  preferredWorktreeId?: string | null,
  requestedScopeId?: string
) {
  return chooseGitChangesScope(scopeList, {
    activeScopeId: activeScopeId.value,
    preferredWorktreeId,
    requestedScopeId,
  });
}

async function ensureLoaded(options?: { scopeId?: string; fresh?: boolean }) {
  changesUpdateCheckController.cancel();
  if (!props.projectId || !props.isActive) {
    changesLoadController.cancel();
    panelLoading.value = false;
    return;
  }

  const loadHandle = changesLoadController.begin();
  panelLoading.value = true;
  panelError.value = '';
  try {
    const nextScopes = await fileManagerApi.listScopes(props.projectId, {
      signal: loadHandle.signal,
    });
    if (!changesLoadController.isCurrent(loadHandle)) return;
    scopes.value = nextScopes;
    const scope = chooseScope(nextScopes, selectedWorktreeId.value, options?.scopeId);
    if (!scope) {
      if (!changesLoadController.isCurrent(loadHandle)) return;
      changesResult.value = null;
      selectedChangePath.value = '';
      clearPreviewState();
      emitSummaryChange();
      return;
    }

    const result = await fileManagerApi.listChanges(props.projectId, scope.id, {
      ...buildGitChangesRequestOptions(ignoreUntracked.value),
      fresh: options?.fresh,
      signal: loadHandle.signal,
    });
    if (!changesLoadController.isCurrent(loadHandle)) return;
    activeScopeId.value = result.scope.id;
    changesResult.value = result;
    pendingChangesUpdate.value = false;
    emitSummaryChange();
    await syncSelectionAfterLoad();
  } catch (error) {
    if (!changesLoadController.isCurrent(loadHandle)) return;
    if (error instanceof Error && error.name === 'AbortError') return;
    panelError.value = error instanceof Error ? error.message : t('common.error');
  } finally {
    if (changesLoadController.isCurrent(loadHandle)) {
      panelLoading.value = false;
      changesLoadController.release(loadHandle);
    }
  }
}

async function syncSelectionAfterLoad() {
  const existingRow = orderedRows.value.find(item => item.key === selectedRowKey.value);
  if (existingRow) {
    await selectChangeRow(existingRow, {
      openMobilePreview: !useMobilePreview.value || mobilePreviewVisible.value,
    });
    return;
  }

  const selection = resolveGitChangeSelectionAfterLoad(
    filteredEntries.value,
    selectedChangePath.value
  );
  if (!selection.shouldLoadEntry || !selection.entry) {
    selectedChangePath.value = selection.selectedPath;
    clearPreviewState();
    return;
  }

  const matchedRow =
    orderedRows.value.find(item => item.entry.path === selection.entry!.path) ?? null;
  if (matchedRow) {
    await selectChangeRow(matchedRow, {
      openMobilePreview: !useMobilePreview.value || mobilePreviewVisible.value,
    });
  }
}

function syncSelectionWithFilter() {
  const retained = resolveRetainedGitChangeEntry(filteredEntries.value, selectedChangePath.value);
  if (retained || !selectedChangePath.value) return;
  selectedChangePath.value = '';
  clearPreviewState();
}

function clearPreviewState() {
  previewRequestToken += 1;
  previewMode.value = 'diff';
  previewResult.value = null;
  previewLoading.value = false;
  previewError.value = '';
  previewFallbackText.value = '';
  mobilePreviewVisible.value = false;
  diffResult.value = null;
  diffLoading.value = false;
  diffError.value = '';
}

function emitSummaryChange() {
  emit('summary-change', buildGitChangesBadgeSummary(changesResult.value, ignoreUntracked.value));
}

function resolveDiffTarget(item: GitChangeRowItem): FileManagerDiffTarget {
  if (!partitioned.value.hasStageMetadata) {
    return 'head';
  }
  return item.section === 'staged' ? 'staged' : 'unstaged';
}

async function selectChangeRow(
  item: GitChangeRowItem,
  options?: { openMobilePreview?: boolean }
) {
  selectedChangePath.value = item.entry.path;
  selectedSection.value = item.section;
  const requestToken = ++previewRequestToken;
  previewMode.value = item.entry.status.kind === 'conflicted' && item.entry.exists ? 'file' : 'diff';
  if (useMobilePreview.value && (options?.openMobilePreview ?? true)) {
    mobilePreviewVisible.value = true;
  }
  previewResult.value = null;
  previewLoading.value = item.entry.exists;
  previewError.value = '';
  previewFallbackText.value = '';
  diffResult.value = null;
  diffLoading.value = true;
  diffError.value = '';

  const target = resolveDiffTarget(item);
  const diffPromise = loadDiff(item.entry, target, requestToken);
  const previewPromise = item.entry.exists ? loadPreview(item.entry, requestToken) : Promise.resolve();
  await Promise.all([diffPromise, previewPromise]);
}

async function loadDiff(
  entry: FileManagerChangeEntry,
  target: FileManagerDiffTarget,
  requestToken: number
) {
  if (!activeScopeId.value) return;
  try {
    const result = await fileManagerApi.diff(props.projectId, activeScopeId.value, entry.path, target);
    if (requestToken !== previewRequestToken) return;
    diffResult.value = result;
  } catch (error) {
    if (requestToken !== previewRequestToken) return;
    diffResult.value = null;
    diffError.value = error instanceof Error ? error.message : t('common.error');
  } finally {
    if (requestToken === previewRequestToken) {
      diffLoading.value = false;
    }
  }
}

async function loadPreview(entry: FileManagerChangeEntry, requestToken: number) {
  if (!activeScopeId.value) return;
  try {
    const result = await fileManagerApi.preview(props.projectId, activeScopeId.value, entry.path);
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
}

function navigateRelative(delta: -1 | 1) {
  const rows = orderedRows.value;
  if (!rows.length) return;
  const nextIndex = Math.min(rows.length - 1, Math.max(0, selectedRowIndex.value + delta));
  const target = rows[nextIndex];
  if (target && target.key !== selectedRowKey.value) {
    void selectChangeRow(target);
  }
}

function handleListKeydown(event: KeyboardEvent) {
  if (event.key === 'ArrowDown') {
    event.preventDefault();
    navigateRelative(1);
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    navigateRelative(-1);
  }
}

// Git Actions: Stage / Unstage / Discard / Commit
async function runGitAction(fn: () => Promise<void>) {
  if (!activeScopeId.value || gitActionBusy.value) return;
  gitActionBusy.value = true;
  try {
    await fn();
    await reloadChanges();
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  } finally {
    gitActionBusy.value = false;
  }
}

function handleStageFile(path: string) {
  void runGitAction(() =>
    fileManagerApi.stageChanges(props.projectId, activeScopeId.value, { paths: [path] })
  );
}

function handleStageAll() {
  void runGitAction(() =>
    fileManagerApi.stageChanges(props.projectId, activeScopeId.value, { all: true })
  );
}

function handleUnstageFile(path: string) {
  void runGitAction(() =>
    fileManagerApi.unstageChanges(props.projectId, activeScopeId.value, { paths: [path] })
  );
}

function handleUnstageAll() {
  void runGitAction(() =>
    fileManagerApi.unstageChanges(props.projectId, activeScopeId.value, { all: true })
  );
}

function confirmDiscardFile(entry: FileManagerChangeEntry) {
  dialog.warning({
    title: t('gitChanges.discardConfirmTitle'),
    content: t('gitChanges.discardConfirmText', { path: entry.path }),
    positiveText: t('gitChanges.discardAction'),
    negativeText: t('common.cancel'),
    onPositiveClick: async () => {
      await runGitAction(() =>
        fileManagerApi.discardChanges(props.projectId, activeScopeId.value, [entry.path])
      );
    },
  });
}

async function handleCommit() {
  const msg = commitMessage.value.trim();
  if (!msg || !activeScopeId.value || committing.value) return;
  const stageAll = partitioned.value.staged.length === 0;
  committing.value = true;
  try {
    await fileManagerApi.commitChanges(props.projectId, activeScopeId.value, {
      message: msg,
      stageAll,
      noGpgSign: commitNoGpgSign.value,
    });
    commitMessage.value = '';
    message.success(t('gitChanges.commitSuccess'));
    await reloadChanges();
  } catch (error) {
    message.error(error instanceof Error ? error.message : t('common.error'));
  } finally {
    committing.value = false;
  }
}

function handleCommitKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
    event.preventDefault();
    void handleCommit();
  }
}

function emitOpenInFiles(path: string) {
  if (!activeScopeId.value || !path) return;
  closeMobilePreview();
  emit('open-in-files', { scopeId: activeScopeId.value, path });
}

// Refresh & polling
function stopRefreshTimer() {
  gitRefreshLoop.stop();
}

function startRefreshTimer() {
  stopRefreshTimer();
  if (typeof window === 'undefined' || !props.isActive || !gitFeaturesAvailable.value || !props.projectId) {
    return;
  }
  gitRefreshLoop.start();
}

async function reloadChanges() {
  changesUpdateCheckController.cancel();
  await ensureLoaded({ scopeId: activeScopeId.value, fresh: true });
  gitRefreshLoop.reset();
}

async function checkForChangesUpdate(): Promise<boolean> {
  if (
    !props.projectId ||
    !props.isActive ||
    !activeScopeId.value ||
    !changesResult.value ||
    pendingChangesUpdate.value ||
    panelLoading.value
  ) {
    return false;
  }
  const loadHandle = changesUpdateCheckController.begin();
  try {
    const result = await fileManagerApi.listChanges(props.projectId, activeScopeId.value, {
      ...buildGitChangesProbeOptions(ignoreUntracked.value),
      signal: loadHandle.signal,
    });
    if (!changesUpdateCheckController.isCurrent(loadHandle)) return false;
    const changed = hasPendingGitChangesUpdate(changesResult.value.changeToken, result.changeToken);
    pendingChangesUpdate.value = changed;
    return changed;
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') return false;
    throw error;
  } finally {
    if (changesUpdateCheckController.isCurrent(loadHandle)) {
      changesUpdateCheckController.release(loadHandle);
    }
  }
}

async function handleScopeChange(scopeId: string | null) {
  if (!scopeId) return;
  pendingChangesUpdate.value = false;
  selectedChangePath.value = '';
  clearPreviewState();
  await ensureLoaded({ scopeId });
}

function handlePreviewModeChange(mode: FilePreviewMode) {
  previewMode.value = mode;
}

function formatStatusLabel(status: FileManagerChangeEntry['status']) {
  return t(`fileManager.gitStatus.${status.kind}`);
}

function buildPreviewMeta(entry: FileManagerChangeEntry | null) {
  if (!entry) return '';
  const parts = [formatStatusLabel(entry.status), formatGitChangeStat(entry)];
  if (entry.status.kind === 'renamed' && entry.status.previousPath) {
    parts.push(t('fileManager.renamedFrom', { path: entry.status.previousPath }));
  }
  return parts.filter(Boolean).join(' · ');
}

function downloadSelectedFile() {
  if (!selectedChange.value?.exists || !activeScopeId.value) return;
  fileManagerApi.startBrowserDownload(
    fileManagerApi.buildContentUrl(
      props.projectId,
      activeScopeId.value,
      selectedChange.value.path,
      'attachment'
    )
  );
}

// Split pane resizing
function startSidebarResize(event: MouseEvent) {
  event.preventDefault();
  const startX = event.clientX;
  const startWidth = sidebarWidth.value;
  isSidebarResizing.value = true;

  const onMove = (moveEvent: MouseEvent) => {
    sidebarWidth.value = Math.min(
      SIDEBAR_MAX_WIDTH,
      Math.max(SIDEBAR_MIN_WIDTH, startWidth + (moveEvent.clientX - startX))
    );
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

// Mobile preview history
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
}

function handleMobilePreviewVisibilityChange(show: boolean) {
  if (show) mobilePreviewVisible.value = true;
  else closeMobilePreview();
}

function closeMobilePreview() {
  if (!mobilePreviewVisible.value && !mobilePreviewHistoryActive.value) return;
  mobilePreviewVisible.value = false;
}

watch(
  () => [props.projectId, selectedWorktreeId.value] as const,
  (current, previous) => {
    if (!previous || (current[0] === previous[0] && current[1] === previous[1])) return;
    changesResult.value = null;
    selectedChangePath.value = '';
    pendingChangesUpdate.value = false;
    clearPreviewState();
  }
);

watch(
  () => [props.projectId, props.isActive] as const,
  async ([projectId, isActive]) => {
    if (!projectId || !isActive) {
      stopRefreshTimer();
      changesLoadController.cancel();
      changesUpdateCheckController.cancel();
      panelLoading.value = false;
      return;
    }
    await ensureLoaded();
    startRefreshTimer();
  },
  { immediate: true }
);

watch(
  () => normalizedSearch.value,
  () => syncSelectionWithFilter()
);

watch(
  () => ignoreUntracked.value,
  () => {
    pendingChangesUpdate.value = false;
    syncSelectionWithFilter();
    emitSummaryChange();
    void ensureLoaded({ scopeId: activeScopeId.value });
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

watch(
  () => gitFeaturesAvailable.value,
  enabled => {
    if (!enabled) stopRefreshTimer();
    else startRefreshTimer();
  }
);

onMounted(() => {
  if (typeof window !== 'undefined') {
    window.addEventListener('popstate', handleMobilePreviewPopState);
  }
});

onBeforeUnmount(() => {
  stopRefreshTimer();
  changesLoadController.cancel();
  changesUpdateCheckController.cancel();
  if (typeof window !== 'undefined') {
    window.removeEventListener('popstate', handleMobilePreviewPopState);
  }
});
</script>

<style scoped>
.git-changes-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  background: var(--app-surface);
  color: var(--app-text-primary);
}

.git-changes-panel.is-resizing {
  user-select: none;
  cursor: col-resize;
}

.git-changes-workbench {
  display: flex;
  flex: 1;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
}

.changes-sidebar {
  display: flex;
  flex-direction: column;
  flex: 0 0 auto;
  min-width: 220px;
  max-width: 540px;
  min-height: 0;
  background: var(--app-surface-sunken);
  border-right: 1px solid var(--app-border);
  overflow: hidden;
}

.changes-header {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 40px;
  padding: 0 8px 0 10px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface) 88%, var(--app-surface-sunken) 12%);
  flex-shrink: 0;
}

.changes-scope-wrap {
  flex: 1;
  min-width: 0;
}

.changes-scope-select {
  width: 100%;
}

.changes-scope-title {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 600;
}

.changes-scope-title span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.changes-scope-icon {
  color: var(--app-text-muted);
  flex-shrink: 0;
}

.changes-header-stats {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--app-surface-sunken);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}

.stat-count {
  color: var(--app-text-secondary);
}

.stat-add {
  color: var(--app-change-addition, #15803d);
}

.stat-del {
  color: var(--app-change-deletion, #dc2626);
}

.changes-header-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.changes-icon-btn {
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

.changes-icon-btn:hover:not(:disabled) {
  background: var(--app-surface-hover);
  color: var(--app-text-primary);
}

.changes-icon-btn.is-active {
  background: var(--app-accent-soft);
  color: var(--app-accent);
}

.changes-icon-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.changes-icon-btn.is-spinning :deep(.n-icon) {
  animation: changes-spin 0.9s linear infinite;
}

@keyframes changes-spin {
  to {
    transform: rotate(360deg);
  }
}

.changes-search-bar {
  padding: 6px 8px;
  border-bottom: 1px solid color-mix(in srgb, var(--app-border) 75%, transparent);
  flex-shrink: 0;
}

.changes-search-input {
  width: 100%;
}

.changes-search-icon {
  color: var(--app-text-muted);
}

.changes-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 5px 10px;
  font-size: 11.5px;
  border-bottom: 1px solid var(--app-border);
  flex-shrink: 0;
}

.changes-banner.is-info {
  background: color-mix(in srgb, var(--app-info, #0284c7) 10%, var(--app-surface));
  color: var(--app-info, #0284c7);
}

.changes-banner.is-warn {
  background: color-mix(in srgb, var(--app-warning, #d97706) 11%, var(--app-surface));
  color: var(--app-warning, #b45309);
}

.changes-banner-btn {
  border: none;
  border-radius: 4px;
  background: color-mix(in srgb, currentColor 14%, transparent);
  color: inherit;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  cursor: pointer;
  flex-shrink: 0;
}

.changes-list-spin {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.changes-list-spin :deep(.n-spin-body),
.changes-list-spin :deep(.n-spin-container),
.changes-list-spin :deep(.n-spin-content) {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.changes-list-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding-bottom: 12px;
  outline: none;
  scrollbar-width: thin;
}

.changes-empty-state {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 180px;
  padding: 16px;
  color: var(--app-text-muted);
  font-size: 12.5px;
  text-align: center;
}

.changes-sections {
  display: flex;
  flex-direction: column;
}

.changes-section + .changes-section {
  border-top: 1px solid var(--app-border);
}

.section-header {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 8px;
  background: color-mix(in srgb, var(--app-surface) 60%, var(--app-surface-sunken) 40%);
  color: var(--app-text-secondary);
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.02em;
  cursor: pointer;
  user-select: none;
}

.section-header:hover {
  color: var(--app-text-primary);
}

.section-chevron {
  color: var(--app-text-muted);
  flex-shrink: 0;
}

.section-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.section-count {
  padding: 0 6px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--app-border) 65%, transparent);
  color: var(--app-text-secondary);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
}

.section-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.change-folder-row {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding-right: 10px;
  color: var(--app-text-secondary);
  font-size: 12px;
  cursor: pointer;
  user-select: none;
}

.change-folder-row:hover {
  background: color-mix(in srgb, var(--app-surface-hover) 80%, transparent);
  color: var(--app-text-primary);
}

.folder-chevron {
  color: var(--app-text-muted);
  flex-shrink: 0;
}

.folder-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.folder-count {
  color: var(--app-text-muted);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
}

.change-file-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding-right: 8px;
  font-size: 12.5px;
  color: var(--app-text-primary);
  cursor: pointer;
  user-select: none;
  transition: background 90ms ease;
}

.change-file-row.is-flat {
  padding-left: 10px;
}

.change-file-row:hover {
  background: color-mix(in srgb, var(--app-surface-hover) 85%, transparent);
}

.change-file-row.is-active {
  background: var(--app-accent-soft);
  font-weight: 500;
}

.change-file-row.is-active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 4px;
  bottom: 4px;
  width: 2.5px;
  border-radius: 0 2px 2px 0;
  background: var(--app-accent);
}

.change-flat-label {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.change-file-name {
  flex-shrink: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.change-file-row:not(.is-flat) .change-file-name {
  flex: 1;
  min-width: 0;
}

.change-file-row.status-deleted .change-file-name {
  text-decoration: line-through;
  opacity: 0.78;
}

.change-file-dir {
  color: var(--app-text-muted);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex-shrink: 1;
}

.change-file-tail {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.change-file-stats {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.change-status-letter {
  width: 14px;
  text-align: center;
  font-size: 11px;
  font-weight: 700;
}

.change-status-letter.status-modified,
.change-status-letter.status-dirty {
  color: var(--app-warning, #b45309);
}

.change-status-letter.status-added,
.change-status-letter.status-untracked {
  color: var(--app-change-addition, #15803d);
}

.change-status-letter.status-deleted,
.change-status-letter.status-conflicted {
  color: var(--app-change-deletion, #dc2626);
}

.change-status-letter.status-renamed {
  color: var(--app-info, #0284c7);
}

.change-row-hover-actions {
  display: none;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.change-file-row:hover .change-file-tail {
  display: none;
}

.change-file-row:hover .change-row-hover-actions {
  display: inline-flex;
}

.row-action-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-secondary);
  cursor: pointer;
}

.row-action-btn:hover:not(:disabled) {
  background: var(--app-surface-raised);
  color: var(--app-text-primary);
}

.row-action-btn.is-danger:hover:not(:disabled) {
  color: var(--app-error, #dc2626);
}

.row-action-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

/* Quick Commit Box */
.changes-commit-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px;
  border-top: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface) 92%, var(--app-surface-sunken) 8%);
  flex-shrink: 0;
}

.changes-commit-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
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

.changes-preview-pane {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--app-surface);
}

.git-changes-mobile-preview-modal {
  width: 100vw;
  max-width: 100vw;
  margin: 0;
}

.git-changes-mobile-preview-surface {
  width: 100vw;
  min-height: min(100vh, 100dvh);
  background: var(--app-surface);
  overflow: hidden;
}

@media (max-width: 900px) {
  .changes-sidebar {
    width: 100% !important;
    max-width: none;
    border-right: none;
  }

  .change-file-row {
    height: 36px;
  }

  .change-file-row:hover .change-file-tail {
    display: inline-flex;
  }

  .change-file-row:hover .change-row-hover-actions {
    display: none;
  }
}
</style>
