<template>
  <div class="recent-projects">
    <div class="recent-projects-header">
      <div class="project-quick-search-bar">
        <div class="project-search-input-wrap" :class="{ 'has-query': hasSearchQuery }">
          <n-icon size="14" class="project-search-icon" aria-hidden="true">
            <SearchOutline />
          </n-icon>
          <input
            ref="searchInputRef"
            v-model="searchQuery"
            type="text"
            class="project-search-input"
            :placeholder="t('project.quickSearchPlaceholder')"
            :aria-label="t('project.quickSearchPlaceholder')"
            autocomplete="off"
            spellcheck="false"
            @keydown="handleSearchKeydown"
          />
          <button
            v-if="hasSearchQuery"
            type="button"
            class="project-search-clear"
            :aria-label="t('common.close')"
            @click="clearSearch"
          >
            <n-icon size="13"><CloseOutline /></n-icon>
          </button>
        </div>
        <div class="project-header-actions">
          <n-tooltip placement="bottom" :delay="250">
            <template #trigger>
              <button
                type="button"
                class="sidebar-icon-btn"
                :aria-label="t('project.addProject')"
                @click="showCreateDialog = true"
              >
                <n-icon size="16"><AddOutline /></n-icon>
              </button>
            </template>
            {{ t('project.addProject') }}
          </n-tooltip>
          <n-tooltip placement="bottom" :delay="250">
            <template #trigger>
              <button
                type="button"
                class="sidebar-icon-btn"
                :aria-label="t('nav.settings')"
                @click="handleGoToSettings"
              >
                <n-icon size="15"><SettingsOutline /></n-icon>
              </button>
            </template>
            {{ t('nav.settings') }}
          </n-tooltip>
        </div>
      </div>
    </div>

    <div v-if="hasSearchQuery || showAllProjects" class="project-list-section-bar">
      <span class="project-list-section-label">
        {{ hasSearchQuery ? t('project.searchResultsSection') : t('project.allProjectsSection') }}
      </span>
      <span class="project-list-section-count">{{ displayedProjects.length }}</span>
    </div>

    <div v-if="displayedProjects.length === 0" class="empty-state">
      <div class="empty-state-inner">
        <n-text depth="3" class="empty-state-text">
          {{
            loading
              ? t('common.loading')
              : hasSearchQuery
                ? t('project.quickSearchEmpty')
                : t('common.noRecentProjects')
          }}
        </n-text>
        <n-button
          v-if="!loading"
          size="tiny"
          secondary
          class="empty-state-action"
          @click="showCreateDialog = true"
        >
          <template #icon>
            <n-icon size="13"><AddOutline /></n-icon>
          </template>
          {{ t('project.addProject') }}
        </n-button>
      </div>
    </div>

    <n-scrollbar v-else class="projects-scrollbar">
      <TransitionGroup
        tag="div"
        class="projects-list"
        :class="{ 'is-searching': hasSearchQuery }"
        :style="{ '--active-project-index': activeProjectIndex }"
        name="project-switch"
      >
        <div
          v-for="(project, index) in displayedProjects"
          :key="project.id"
          class="project-list-row"
          @contextmenu="handleContextMenu($event, project.id)"
        >
          <n-popover
            trigger="hover"
            placement="right-start"
            :disabled="isMobile || !isProjectSummaryPopoverEnabled(project.id)"
            content-style="padding: 4px 6px;"
          >
            <template #trigger>
              <button
                type="button"
                class="project-item"
                :class="{
                  active: project.id === currentProjectId,
                  'is-pinned': project.priority,
                  'is-keyboard-selected': hasSearchQuery && index === highlightedIndex,
                }"
                :aria-current="project.id === currentProjectId ? 'page' : undefined"
                @mouseenter="hasSearchQuery && (highlightedIndex = index)"
                @click="handleSelectProject(project.id)"
              >
                <span class="project-name-row">
                  <ProjectSidebarIcon
                    :badge="projectBadges.get(project.id)"
                    :icon="projectIcons[project.id]"
                    :active="project.id === currentProjectId"
                  />
                  <span class="project-name" :title="project.name">
                    <template
                      v-for="(seg, segIdx) in getHighlightSegments(project.name)"
                      :key="segIdx"
                    >
                      <mark v-if="seg.match" class="sidebar-search-mark">{{ seg.text }}</mark>
                      <template v-else>{{ seg.text }}</template>
                    </template>
                  </span>
                </span>
                <span
                  v-if="!project.hidePath && project.path"
                  class="project-path"
                  :title="project.path"
                >
                  <template
                    v-for="(seg, segIdx) in getHighlightSegments(project.path)"
                    :key="segIdx"
                  >
                    <mark v-if="seg.match" class="sidebar-search-mark">{{ seg.text }}</mark>
                    <template v-else>{{ seg.text }}</template>
                  </template>
                </span>
              </button>
            </template>

            <ProjectAiStatusSummaryCard :project-id="project.id" compact />
          </n-popover>
          <button
            v-if="project.priority"
            type="button"
            class="project-unpin"
            :style="{ color: priorityColors[project.priority] }"
            :title="t('project.unpinProject')"
            :aria-label="t('project.unpinProject')"
            @click="handleSetPriority(project.id, null)"
          >
            <n-icon size="13" aria-hidden="true">
              <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
                <path
                  fill="currentColor"
                  d="M16,12V4H17V2H7V4H8V12L6,14V16H11.2V22H12.8V16H18V14L16,12Z"
                />
              </svg>
            </n-icon>
          </button>
        </div>

        <div
          v-if="!hasSearchQuery && hasMoreProjectsThanRecent"
          key="toggle-projects"
          class="projects-list-toggle-wrap"
        >
          <button
            type="button"
            class="projects-list-toggle-btn"
            :aria-expanded="showAllProjects"
            @click="showAllProjects = !showAllProjects"
          >
            <n-icon :size="16" aria-hidden="true">
              <ChevronUpOutline v-if="showAllProjects" />
              <ChevronDownOutline v-else />
            </n-icon>
            {{
              showAllProjects
                ? t('project.showRecentOnly')
                : t('project.showAllInline', { count: projectStore.projects.length })
            }}
          </button>
        </div>
      </TransitionGroup>
    </n-scrollbar>

    <n-dropdown
      placement="bottom-start"
      trigger="manual"
      :x="contextMenu.x"
      :y="contextMenu.y"
      :options="contextMenuOptions"
      :show="contextMenu.show"
      :on-clickoutside="handleClickOutside"
      @select="handleContextMenuSelect"
    />

    <ProjectIconDialog
      v-if="iconProject"
      :name="iconProject.name"
      :badge="projectBadges.get(iconProject.id)"
      :icon="projectIcons[iconProject.id]"
      @save="saveProjectIcon"
      @close="iconProject = null"
    />

    <div class="version-info-container">
      <a
        class="version-info"
        href="https://github.com/fy0/CodeKanban"
        target="_blank"
        rel="noopener noreferrer"
        :title="brandTitle"
        @click.prevent="handleAppNameClick"
      >
        <span class="app-logo-shell">
          <img :src="appLogoSrc" alt="CodeKanban" class="app-logo" />
        </span>
        <span class="version-info-meta">
          <n-text class="version-app-name">{{ appStore.appInfo.name }}</n-text>
          <span class="version-info-secondary">
            <n-popover v-if="updateInfo?.hasUpdate" trigger="hover" placement="top">
              <template #trigger>
                <n-text
                  type="warning"
                  class="version-text version-text--update"
                  @click.prevent.stop="showUpdateModal = true"
                >
                  <span class="version-text-label">v{{ displayAppVersion }}</span>
                  <n-icon
                    :size="12"
                    class="version-update-icon"
                    :component="ArrowUpCircleOutline"
                  />
                </n-text>
              </template>
              <div class="version-update-popover">
                {{ t('update.newVersionAvailable') }}:
                {{ formatDisplayVersion(updateInfo.latestVersion) }}
              </div>
            </n-popover>
            <n-text v-else depth="3" class="version-text version-text--plain">
              v{{ displayAppVersion }}
            </n-text>
          </span>
        </span>
      </a>

      <n-tooltip placement="top" :delay="250">
        <template #trigger>
          <button
            type="button"
            class="sidebar-icon-btn footer-manage-btn"
            :aria-label="t('project.manageAllProjects')"
            @click="handleOpenProjectManager"
          >
            <n-icon size="14"><GridOutline /></n-icon>
          </button>
        </template>
        {{ t('project.manageAllProjects') }}
      </n-tooltip>
    </div>

    <ProjectCreateDialog v-model:show="showCreateDialog" @success="handleProjectCreated" />

    <n-modal
      v-model:show="showUpdateModal"
      preset="card"
      style="width: 420px"
      :title="t('update.newVersionAvailable')"
    >
      <div style="margin-bottom: 16px">
        <div style="display: flex; align-items: center; gap: 12px; margin-bottom: 12px">
          <span style="color: var(--n-text-color-3)">{{ t('update.currentVersion') }}:</span>
          <n-tag :bordered="false" size="small">{{
            formatDisplayVersion(updateInfo?.currentVersion)
          }}</n-tag>
        </div>
        <div style="display: flex; align-items: center; gap: 12px">
          <span style="color: var(--n-text-color-3)">{{ t('update.latestVersion') }}:</span>
          <n-tag type="success" :bordered="false" size="small">{{
            formatDisplayVersion(updateInfo?.latestVersion)
          }}</n-tag>
        </div>
      </div>

      <n-alert type="info" :bordered="false" style="margin-bottom: 16px">
        <code style="user-select: all">npm install -g codekanban@latest</code>
      </n-alert>

      <template #footer>
        <n-space justify="end">
          <n-button @click="openUpdateUrl">{{ t('update.viewDetails') }}</n-button>
          <n-button type="primary" @click="copyUpdateCommand">{{
            t('update.copyCommand')
          }}</n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useEventListener, useStorage } from '@vueuse/core';
import { useDialog } from 'naive-ui';
import { useProjectStore } from '@/stores/project';
import { useTerminalStore } from '@/stores/terminal';
import { useAppStore } from '@/stores/app';
import {
  AddOutline,
  ArrowUpCircleOutline,
  ChevronDownOutline,
  ChevronUpOutline,
  CloseOutline,
  GridOutline,
  SearchOutline,
  SettingsOutline,
} from '@vicons/ionicons5';
import { useLocale } from '@/composables/useLocale';
import ProjectAiStatusSummaryCard from '@/components/project/ProjectAiStatusSummaryCard.vue';
import ProjectCreateDialog from '@/components/project/ProjectCreateDialog.vue';
import ProjectIconDialog from '@/components/project/ProjectIconDialog.vue';
import ProjectSidebarIcon from '@/components/project/ProjectSidebarIcon.vue';
import { PROJECT_ICONS_KEY, resolveSidebarInitials } from '@/components/project/projectSidebarIcon';
import {
  filterProjectsForQuickSearch,
  splitHighlightSegments,
} from '@/components/project/projectSidebarSearch';
import { useAppClipboard } from '@/composables/useAppClipboard';
import { buildProjectBadgeMap } from '@/utils/projectBadge';
import { formatVersionForDisplay } from '@/utils/versionDisplay';
import type { Project } from '@/types/models';
import type { DropdownOption } from 'naive-ui';
import Apis from '@/api';
import { useReq } from '@/api';

const { t } = useLocale();
const dialog = useDialog();
const { copyText } = useAppClipboard();

interface UpdateInfo {
  currentVersion: string;
  latestVersion: string;
  hasUpdate: boolean;
  updateUrl?: string;
}

interface ContextMenuState {
  show: boolean;
  x: number;
  y: number;
  projectId: string | null;
}

const emit = defineEmits<{ editCurrent: [] }>();
const props = defineProps<{
  currentProjectId: string;
  isMobile?: boolean;
}>();

const appLogoSrc = `${import.meta.env.BASE_URL}favicon.svg?v=2`;

const router = useRouter();
const projectStore = useProjectStore();
const terminalStore = useTerminalStore();
const appStore = useAppStore();

const searchQuery = ref('');
const highlightedIndex = ref(0);
const showAllProjects = ref(false);
const showCreateDialog = ref(false);
const searchInputRef = ref<HTMLInputElement | null>(null);

const updateInfo = ref<UpdateInfo | null>(null);
const showUpdateModal = ref(false);
const contextMenu = ref<ContextMenuState>({
  show: false,
  x: 0,
  y: 0,
  projectId: null,
});

const { send: checkUpdate } = useReq(() => Apis.system.checkUpdate({}));
const { send: updatePriority } = useReq((projectId: string, priority: number | null) =>
  Apis.project.updatePriority({
    pathParams: { id: projectId },
    data: { priority },
  })
);

const loading = computed(() => projectStore.loading);
const recentProjects = computed(() => projectStore.recentProjects);
const iconProject = ref<Project | null>(null);
const projectIcons = useStorage<Record<string, string>>(PROJECT_ICONS_KEY, {});

function saveProjectIcon(icon: string) {
  if (!iconProject.value) return;
  const id = iconProject.value.id;
  if (icon) projectIcons.value[id] = icon;
  else delete projectIcons.value[id];
}

// Assign colors before filtering so searching and pinning keep each project's color.
const projectBadges = computed(() => {
  const names = new Map(projectStore.projects.map(project => [project.id, project.name]));
  return buildProjectBadgeMap([...names.keys()], id => names.get(id) ?? '', resolveSidebarInitials);
});
const hasSearchQuery = computed(() => searchQuery.value.trim().length > 0);
const allProjectsSorted = computed(() => {
  const recentOrder = new Map(recentProjects.value.map((project, index) => [project.id, index]));
  return [...projectStore.projects].sort((a, b) => {
    const prioA = projectStore.getProjectPriority(a.id) ?? 0;
    const prioB = projectStore.getProjectPriority(b.id) ?? 0;
    if (prioA !== prioB) {
      return prioB - prioA;
    }
    const idxA = recentOrder.get(a.id);
    const idxB = recentOrder.get(b.id);
    if (idxA !== undefined && idxB !== undefined) {
      return idxA - idxB;
    }
    if (idxA !== undefined) return -1;
    if (idxB !== undefined) return 1;
    return a.name.localeCompare(b.name);
  });
});
const searchMatchedProjects = computed(() =>
  filterProjectsForQuickSearch(projectStore.projects, searchQuery.value)
);
const displayedProjects = computed(() => {
  if (hasSearchQuery.value) {
    return searchMatchedProjects.value;
  }
  if (showAllProjects.value || recentProjects.value.length === 0) {
    return allProjectsSorted.value;
  }
  // Keep a project opened from search or a deep link visible without
  // changing its activity timestamp or displacing a recent project.
  const current = projectStore.projects.find(project => project.id === props.currentProjectId);
  if (current && !recentProjects.value.some(project => project.id === current.id)) {
    return [...recentProjects.value, current];
  }
  return recentProjects.value;
});
const activeProjectIndex = computed(() =>
  displayedProjects.value.findIndex(project => project.id === props.currentProjectId)
);
const hasMoreProjectsThanRecent = computed(
  () => showAllProjects.value || projectStore.projects.length > displayedProjects.value.length
);

watch([searchQuery, () => displayedProjects.value.length], () => {
  highlightedIndex.value = 0;
});

const topProjectId = computed(() => displayedProjects.value[0]?.id ?? '');
const displayAppVersion = computed(() => formatVersionForDisplay(appStore.appInfo.version));
const brandTitle = computed(() => `${appStore.appInfo.name} v${displayAppVersion.value}`);
const terminalCounts = terminalStore.terminalCounts;

function getHighlightSegments(text: string | null | undefined) {
  return splitHighlightSegments(text, searchQuery.value);
}

function clearSearch() {
  searchQuery.value = '';
  highlightedIndex.value = 0;
}

function handleSearchKeydown(event: KeyboardEvent) {
  const list = displayedProjects.value;
  if (event.key === 'ArrowDown') {
    if (list.length > 0) {
      event.preventDefault();
      highlightedIndex.value = (highlightedIndex.value + 1) % list.length;
    }
    return;
  }
  if (event.key === 'ArrowUp') {
    if (list.length > 0) {
      event.preventDefault();
      highlightedIndex.value = (highlightedIndex.value - 1 + list.length) % list.length;
    }
    return;
  }
  if (event.key === 'Enter') {
    const target = list[highlightedIndex.value] ?? list[0];
    if (target) {
      event.preventDefault();
      handleSelectProject(target.id);
      searchInputRef.value?.blur();
    }
    return;
  }
  if (event.key === 'Escape') {
    event.preventDefault();
    if (hasSearchQuery.value) {
      clearSearch();
    } else {
      searchInputRef.value?.blur();
    }
  }
}

function handleProjectCreated(project?: Project) {
  if (!project) {
    return;
  }
  projectStore.updateProjectInList(project);
  clearSearch();
  void router.push({ name: 'project', params: { id: project.id } });
}

if (typeof window !== 'undefined') {
  useEventListener(window, 'keydown', (event: KeyboardEvent) => {
    if (props.isMobile || event.defaultPrevented) {
      return;
    }
    if (
      (event.metaKey || event.ctrlKey) &&
      !event.altKey &&
      !event.shiftKey &&
      event.key.toLowerCase() === 'k'
    ) {
      const activeEl = document.activeElement as HTMLElement | null;
      const isOwnSearchInput = activeEl !== null && activeEl === searchInputRef.value;
      if (
        !isOwnSearchInput &&
        (activeEl?.closest('.terminal-shell, .cm-editor, .monaco-editor, .n-modal, .n-dialog') ||
          document.querySelector('.n-modal-mask, .n-modal, .n-dialog') ||
          activeEl?.isContentEditable ||
          (activeEl && ['INPUT', 'TEXTAREA', 'SELECT'].includes(activeEl.tagName)))
      ) {
        return;
      }
      const input = searchInputRef.value;
      if (!input || !input.isConnected) {
        return;
      }
      const style = window.getComputedStyle(input);
      if (style.display === 'none' || style.visibility === 'hidden') {
        return;
      }
      event.preventDefault();
      input.focus();
      input.select();
    }
  });
}

const checkForUpdates = async () => {
  try {
    const result = await checkUpdate();
    if (result) {
      updateInfo.value = result;
    }
  } catch (error) {
    console.error('Failed to check for updates:', error);
  }
};

const copyUpdateCommand = async () => {
  const command = 'npm install -g codekanban@latest';
  await copyText(command, {
    failureMessage: t('terminal.copyFailed'),
    successMessage: t('update.commandCopied'),
    onSuccess: () => {
      showUpdateModal.value = false;
    },
  });
};

const openUpdateUrl = () => {
  if (updateInfo.value?.updateUrl) {
    window.open(updateInfo.value.updateUrl, '_blank', 'noopener,noreferrer');
  }
};

const formatDisplayVersion = (version?: string | null) =>
  version ? formatVersionForDisplay(version) : '';
const handleAppNameClick = () => {
  dialog.info({
    title: t('nav.visitProjectConfirm'),
    content: t('nav.visitProjectMessage'),
    positiveText: t('nav.visitNow'),
    negativeText: t('common.cancel'),
    onPositiveClick: () => {
      window.open('https://github.com/fy0/CodeKanban', '_blank', 'noopener,noreferrer');
    },
  });
};

const handleSelectProject = (projectId: string) => {
  clearSearch();
  if (projectId !== props.currentProjectId) {
    router.push({ name: 'project', params: { id: projectId } });
  }
};

const isProjectSummaryPopoverEnabled = (projectId: string) =>
  !hasSearchQuery.value && projectId === props.currentProjectId && projectId === topProjectId.value;

const handleContextMenu = (event: MouseEvent, projectId: string) => {
  event.preventDefault();
  contextMenu.value = {
    show: false,
    x: event.clientX,
    y: event.clientY,
    projectId,
  };

  setTimeout(() => {
    contextMenu.value.show = true;
  }, 0);
};

const handleClickOutside = () => {
  contextMenu.value.show = false;
};

const contextMenuOptions = computed<DropdownOption[]>(() => {
  if (!contextMenu.value.projectId) {
    return [];
  }

  const projectId = contextMenu.value.projectId;
  const project = projectStore.projects.find(item => item.id === projectId);
  const currentPriority = projectStore.getProjectPriority(projectId);
  const isPinned = currentPriority !== null;
  const hasTerminals = terminalCounts.get(projectId) && terminalCounts.get(projectId)! > 0;
  const isRecent = Boolean(project?.lastAccessedAt);

  const options: DropdownOption[] = [
    {
      label: t('project.edit'),
      key: 'edit',
    },
    {
      label: t('project.customizeIcon'),
      key: 'customize-icon',
    },
    {
      type: 'divider',
      key: 'd1',
    },
    {
      label: isPinned ? t('project.unpinProject') : t('project.pinProject'),
      key: 'toggle-pin',
    },
    {
      label: t('project.setPriority'),
      key: 'priority',
      children: [
        { label: t('project.priority5'), key: 'priority-5' },
        { label: t('project.priority4'), key: 'priority-4' },
        { label: t('project.priority3'), key: 'priority-3' },
        { label: t('project.priority2'), key: 'priority-2' },
        { label: t('project.priority1'), key: 'priority-1' },
      ],
    },
    {
      type: 'divider',
      key: 'd2',
    },
    {
      label: t('project.closeAllTerminals'),
      key: 'close-all-terminals',
      disabled: !hasTerminals,
    },
  ];

  if (isRecent) {
    options.push(
      {
        type: 'divider',
        key: 'd3',
      },
      {
        label: t('project.removeFromRecent'),
        key: 'remove',
      }
    );
  }

  return options;
});

const handleSetPriority = async (projectId: string, priority: number | null) => {
  try {
    const result = await updatePriority(projectId, priority);
    if (result?.item) {
      projectStore.updateProjectInList(result.item);
    }
  } catch (error) {
    console.error('Failed to update project priority:', error);
  }
};

const handleContextMenuSelect = async (key: string) => {
  const projectId = contextMenu.value.projectId;
  if (!projectId) {
    return;
  }

  contextMenu.value.show = false;

  switch (key) {
    case 'customize-icon':
      iconProject.value = projectStore.projects.find(project => project.id === projectId) ?? null;
      break;
    case 'edit':
      if (projectId === props.currentProjectId) {
        emit('editCurrent');
      } else {
        router.push({ name: 'project', params: { id: projectId } }).then(() => {
          emit('editCurrent');
        });
      }
      break;
    case 'toggle-pin':
      await handleSetPriority(projectId, projectStore.getProjectPriority(projectId) ? null : 5);
      break;
    case 'priority-5':
      await handleSetPriority(projectId, 5);
      break;
    case 'priority-4':
      await handleSetPriority(projectId, 4);
      break;
    case 'priority-3':
      await handleSetPriority(projectId, 3);
      break;
    case 'priority-2':
      await handleSetPriority(projectId, 2);
      break;
    case 'priority-1':
      await handleSetPriority(projectId, 1);
      break;
    case 'close-all-terminals': {
      const terminalCount = terminalCounts.get(projectId) || 0;
      const project = projectStore.projects.find(item => item.id === projectId);
      dialog.warning({
        title: t('project.closeAllTerminals'),
        content: t('project.closeAllTerminalsConfirm', {
          count: terminalCount,
          name: project?.name || '',
        }),
        positiveText: t('common.confirm'),
        negativeText: t('common.cancel'),
        onPositiveClick: async () => {
          try {
            await terminalStore.closeAllSessions(projectId);
          } catch (error) {
            console.error('Failed to close all terminals:', error);
          }
        },
      });
      break;
    }
    case 'remove':
      projectStore.removeRecentProject(projectId);
      break;
  }
};

const handleOpenProjectManager = () => {
  void router.push({ path: '/projects' });
};

const handleGoToSettings = () => {
  void router.push('/settings');
};

const priorityColors: Record<number, string> = {
  5: '#e74c3c',
  4: '#ff9800',
  3: '#ffc107',
  2: '#4caf50',
  1: '#2196f3',
};

onMounted(() => {
  if (projectStore.projects.length === 0) {
    void projectStore.fetchProjects({ silent: true });
  }
  terminalStore.loadTerminalCounts();
  setTimeout(checkForUpdates, 2000);
});
</script>

<style scoped>
.recent-projects {
  --project-gutter: 8px;
  --project-line-height: 16px;
  --project-column-gap: 6px;
  --project-line-gap: 4px;
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--app-surface, var(--n-color, #ffffff));
  color: var(--app-text-primary, var(--n-text-color-1, #333333));
  overflow: hidden;
}

.recent-projects-header {
  --recent-projects-header-height: 46px;
  container-type: inline-size;
  display: flex;
  align-items: center;
  height: var(--recent-projects-header-height);
  min-height: var(--recent-projects-header-height);
  max-height: var(--recent-projects-header-height);
  padding: 0 var(--project-gutter);
  box-sizing: border-box;
  border-bottom: 1px solid var(--app-border, var(--n-border-color, #e0e0e0));
  overflow: hidden;
  white-space: nowrap;
}

.project-quick-search-bar {
  display: flex;
  align-items: center;
  gap: 3px;
  width: 100%;
  min-width: 0;
}

.project-search-input-wrap {
  position: relative;
  flex: 1 1 auto;
  min-width: 0;
  height: 28px;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 6px;
  border-radius: min(var(--ck-radius, 4px), 4px);
  border: 1px solid color-mix(in srgb, var(--app-border, #e0e0e0) 88%, transparent);
  background: var(--app-surface-sunken, rgba(15, 23, 42, 0.03));
  color: var(--app-text-primary, #1f2937);
  transition:
    border-color 0.16s ease,
    background-color 0.16s ease,
    box-shadow 0.16s ease;
}

.project-search-input-wrap:hover {
  border-color: var(--app-control-border-hover, var(--app-border-strong, #c8cdd6));
}

.project-search-input-wrap:focus-within {
  border-color: color-mix(
    in srgb,
    var(--app-accent, var(--n-primary-color)) 58%,
    var(--app-border, #e0e0e0)
  );
  background: var(--app-surface, #ffffff);
  box-shadow: 0 0 0 2px
    color-mix(in srgb, var(--app-accent, var(--n-primary-color)) 10%, transparent);
}

.project-search-icon {
  flex: 0 0 auto;
  color: var(--app-text-muted, #8c95a6);
  pointer-events: none;
}

.project-search-input-wrap:focus-within .project-search-icon {
  color: var(--app-accent, var(--n-primary-color));
}

.project-search-input {
  flex: 1 1 auto;
  min-width: 0;
  width: 100%;
  height: 100%;
  border: 0;
  outline: none;
  padding: 0;
  background: transparent;
  color: var(--app-text-primary, inherit);
  font: inherit;
  font-size: 12.5px;
  line-height: 1;
  text-overflow: ellipsis;
}

.project-search-input::placeholder {
  color: var(--app-text-muted, #8c95a6);
}

.project-search-clear {
  flex: 0 0 auto;
  width: 18px;
  height: 18px;
  padding: 0;
  border: 0;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: transparent;
  color: var(--app-text-muted, #8c95a6);
  cursor: pointer;
  transition:
    background-color 0.14s ease,
    color 0.14s ease;
}

.project-search-clear:hover {
  background: var(--app-surface-hover, rgba(0, 0, 0, 0.06));
  color: var(--app-text-primary, inherit);
}

.project-header-actions {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

@container (max-width: 180px) {
  .project-header-actions .sidebar-icon-btn {
    width: 24px;
    min-width: 24px;
  }

  .project-search-input-wrap.has-query .project-search-icon {
    display: none;
  }
}

@container (max-width: 146px) {
  .project-search-icon {
    display: none;
  }
}

.sidebar-icon-btn {
  width: 28px;
  min-width: 28px;
  height: 28px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: min(var(--ck-radius, 4px), 4px);
  background: transparent;
  color: var(--app-text-secondary, #586170);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition:
    background-color 0.15s ease,
    color 0.15s ease,
    border-color 0.15s ease;
}

.sidebar-icon-btn:hover {
  background: var(--app-surface-hover, rgba(0, 0, 0, 0.05));
  color: var(--app-text-primary, #1f2937);
}

.sidebar-icon-btn:focus-visible {
  outline: 2px solid var(--app-focus-ring, var(--app-accent));
  outline-offset: 1px;
}

.project-list-section-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px var(--project-gutter) 2px;
  font-size: 11px;
  font-weight: 400;
  color: var(--app-text-muted, #8c95a6);
  letter-spacing: 0.02em;
}

.project-list-section-count {
  font-variant-numeric: tabular-nums;
  opacity: 0.85;
}

.sidebar-search-mark {
  background: var(--app-accent-soft, rgba(79, 70, 229, 0.16));
  color: var(--app-accent, var(--n-primary-color));
  border-radius: 3px;
  padding: 0 1px;
  font-weight: 400;
}

.empty-state {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 28px 14px;
  text-align: center;
}

.empty-state-inner {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.empty-state-text {
  font-size: 12.5px;
}

.projects-scrollbar {
  flex: 1;
  min-height: 0;
}

.projects-scrollbar :deep(.n-scrollbar-container) {
  overflow-x: hidden !important;
}

.projects-scrollbar :deep(.n-scrollbar-content) {
  min-width: 0;
  width: 100%;
  display: block;
}

.projects-scrollbar :deep(.n-scrollbar-rail.n-scrollbar-rail--vertical) {
  right: 2px;
}

.projects-list {
  --project-row-height: 54px;
  --list-inset: 6px;
  --project-motion: 200ms cubic-bezier(0.2, 0.7, 0.3, 1);
  min-height: 0;
  width: 100%;
  box-sizing: border-box;
  padding: var(--list-inset) 0 12px;
  overflow-x: hidden;
  position: relative;
}

.projects-list:has(.project-item.active)::after {
  content: '';
  position: absolute;
  top: var(--list-inset);
  left: 0;
  width: 3px;
  height: var(--project-row-height);
  background: var(--app-accent);
  transform: translateY(calc(var(--active-project-index) * var(--project-row-height)));
  pointer-events: none;
  z-index: 2;
}

@media (prefers-reduced-motion: no-preference) {
  .projects-list:not(.is-searching)::after,
  .projects-list:not(.is-searching) .project-switch-move {
    transition: transform var(--project-motion);
  }
}

.project-list-row {
  position: relative;
}

.project-list-row.project-switch-move:has(.active) {
  z-index: 1;
  background: var(--app-surface);
}

.project-item {
  display: grid;
  grid-template-columns: var(--project-line-height) minmax(0, 1fr);
  grid-auto-rows: var(--project-line-height);
  align-content: center;
  gap: var(--project-line-gap) var(--project-column-gap);
  width: 100%;
  height: var(--project-row-height);
  box-sizing: border-box;
  padding: 0 var(--project-gutter);
  border: 0;
  background: transparent;
  color: var(--app-text-primary, inherit);
  text-align: left;
  font-family: var(--ck-font, system-ui, sans-serif);
  line-height: var(--project-line-height);
  cursor: pointer;
  transition:
    background-color 0.14s ease,
    color 0.14s ease;
}

.project-name-row {
  display: contents;
}

.project-item.is-pinned .project-name {
  margin-right: 21px;
}

.project-item:hover,
.project-item.is-keyboard-selected {
  background-color: var(--app-surface-hover, rgba(15, 23, 42, 0.04));
}

.project-item.active {
  background-color: color-mix(in srgb, var(--app-accent, var(--n-primary-color)) 9%, transparent);
  color: var(--app-accent, var(--n-primary-color));
}

.project-name,
.project-path {
  grid-column: 2;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-name {
  font-size: 13px;
  font-weight: 400;
}

.project-path {
  font-size: 11px;
  color: var(--app-text-muted, var(--n-text-color-3));
}

.project-unpin {
  position: absolute;
  top: 50%;
  right: 3px;
  transform: translateY(-50%);
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: min(var(--ck-radius, 4px), 4px);
  background: transparent;
  cursor: pointer;
}

.project-list-row:has(.project-path) .project-unpin {
  top: calc(50% - (var(--project-line-height) + var(--project-line-gap)) / 2);
}

.project-unpin:hover,
.projects-list-toggle-btn:hover {
  background: var(--app-surface-hover, rgba(0, 0, 0, 0.05));
}

.project-item:focus-visible,
.project-unpin:focus-visible,
.projects-list-toggle-btn:focus-visible {
  outline: 2px solid var(--app-focus-ring, var(--app-accent));
  outline-offset: -2px;
}

.projects-list-toggle-wrap {
  padding: 4px;
}

.projects-list-toggle-btn {
  display: flex;
  align-items: center;
  gap: var(--project-column-gap);
  width: 100%;
  padding: 7px 4px;
  border: 0;
  border-radius: min(var(--ck-radius, 6px), 6px);
  background: transparent;
  color: var(--app-text-secondary, #586170);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
}

.version-info-container {
  flex-shrink: 0;
  min-height: 38px;
  padding: 6px 8px 6px 10px;
  box-sizing: border-box;
  border-top: 1px solid var(--app-border, var(--n-border-color));
  background-color: var(--app-sidebar-footer, var(--app-surface, #ffffff));
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  container-type: inline-size;
}

.version-info {
  flex: 1 1 auto;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  column-gap: 8px;
  min-width: 0;
  overflow: hidden;
  text-decoration: none;
  color: inherit;
  background: transparent;
  border: none;
  transition:
    background-color 0.16s ease,
    border-color 0.16s ease;
  cursor: pointer;
  padding: 4px;
  border-radius: 7px;
  margin: -4px 0 -4px -4px;
  text-align: left;
}

.version-info:hover {
  background-color: var(--app-surface-hover, var(--n-item-color-hover));
}

.version-info:focus-visible {
  outline: 2px solid var(--app-focus-ring, #2080f0);
  outline-offset: 2px;
}

.footer-manage-btn {
  flex-shrink: 0;
  opacity: 0.68;
}

.footer-manage-btn:hover {
  opacity: 1;
}

.app-logo-shell {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.version-info-meta {
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  overflow: hidden;
}

.version-info-secondary {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  flex: 1 1 auto;
  overflow: hidden;
}

.version-app-name {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  font-weight: 500;
  letter-spacing: -0.01em;
}

.version-info :deep(.n-text) {
  line-height: 1.2;
}

.version-text--update {
  font-size: 11px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
}

.version-text-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.version-update-icon {
  flex-shrink: 0;
}

.version-text--plain {
  display: block;
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
}

.version-update-popover {
  font-size: 12px;
}

.app-logo {
  width: 18px;
  height: 18px;
  flex-shrink: 0;
  transition: opacity 0.2s ease;
}

@container (max-width: 196px) {
  .version-info {
    column-gap: 5px;
    padding-right: 0;
  }

  .footer-manage-btn {
    width: 24px;
    min-width: 24px;
  }

  .version-info-meta {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-items: start;
    gap: 2px;
  }

  .version-info-secondary {
    min-width: 0;
    justify-content: flex-start;
  }
}

@media (prefers-reduced-motion: reduce) {
  .project-item,
  .project-initial,
  .version-info,
  .app-logo {
    transition-duration: 0.01ms !important;
    animation: none !important;
  }
}
</style>
