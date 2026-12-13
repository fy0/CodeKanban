<template>
  <n-popover
    :show="show"
    trigger="manual"
    placement="top-start"
    :show-arrow="false"
    :animated="false"
    raw
    :z-index="2100"
    @clickoutside="handleClickOutside"
  >
    <template #trigger>
      <button
        ref="triggerRef"
        type="button"
        class="model-picker-trigger model-select"
        :class="{ 'is-open': show, 'is-mobile': isMobile }"
        :aria-expanded="show"
        aria-haspopup="dialog"
        @click.stop="handleTriggerClick"
      >
        <span class="model-picker-trigger-label">
          <n-icon
            v-if="agent === 'codex' && codexFastMode"
            class="model-picker-fast-icon"
            size="12"
            role="img"
            :aria-label="t('webSession.codexFastMode')"
            :title="t('webSession.codexFastMode')"
          >
            <Flash />
          </n-icon>
          <span class="model-picker-trigger-model">
            {{ triggerModelLabel || fallbackAgentLabel }}
          </span>
          <span v-if="showTriggerEffort" class="model-picker-trigger-effort">
            {{ triggerEffortLabel }}
          </span>
        </span>
        <n-icon class="model-picker-trigger-chevron" size="13" aria-hidden="true">
          <ChevronDownOutline />
        </n-icon>
      </button>
    </template>

    <div
      class="model-picker-panel"
      :class="{ 'is-mobile': isMobile }"
      role="dialog"
      :aria-label="t('webSession.agyThinkingLevel')"
      @keydown.esc.stop="handleEscape"
    >
      <div class="model-picker-body">
        <div class="model-picker-models-pane">
          <div class="model-picker-search-header" :class="{ 'is-focused': searchFocused }">
            <n-input
              ref="searchInputRef"
              v-model:value="searchQuery"
              clearable
              :bordered="false"
              size="small"
              :placeholder="searchPlaceholder"
              :aria-label="searchPlaceholder"
              @focus="handleSearchFocus"
              @blur="handleSearchBlur"
              @compositionstart="handleSearchCompositionStart"
              @compositionend="handleSearchCompositionEnd"
            >
              <template #prefix>
                <n-icon size="14" aria-hidden="true"><SearchOutline /></n-icon>
              </template>
            </n-input>
            <n-button
              v-if="showReloadButton"
              class="model-picker-reload-btn"
              quaternary
              size="tiny"
              :loading="modelReloading"
              :disabled="modelReloading"
              :title="t('webSession.reloadModels')"
              :aria-label="t('webSession.reloadModels')"
              :aria-busy="modelReloading"
              @mousedown.prevent.stop
              @click.stop="emit('reloadModels')"
            >
              <template #icon>
                <n-icon size="14"><ReloadOutline /></n-icon>
              </template>
            </n-button>
          </div>

          <div
            v-if="agent === 'agy' && authRequired"
            class="agy-model-auth-notice model-picker-auth-notice"
          >
            <span class="agy-model-auth-notice-text">
              {{
                authConflict
                  ? t('webSession.agyModelMenuAuthConflictHint')
                  : t('webSession.composerHintAgyAuthRequired')
              }}
            </span>
            <n-button
              v-if="authConflict"
              size="tiny"
              type="warning"
              secondary
              :loading="authStateResetting"
              :disabled="authStateResetting"
              @mousedown.prevent.stop
              @click.stop="emit('resetAuthState')"
            >
              {{ t('webSession.agyAuthConflictResetAction') }}
            </n-button>
          </div>

          <div class="model-picker-model-list" role="listbox">
            <template v-if="filteredGroups.length > 0">
              <div v-for="group in filteredGroups" :key="group.key" class="model-picker-group">
                <div v-if="group.label" class="model-picker-group-label">
                  {{ group.label }}
                </div>
                <div
                  v-for="item in group.items"
                  :key="item.key"
                  class="model-picker-model-item"
                  :class="{
                    'is-selected': isItemSelected(item),
                    'is-previewed': isItemPreviewed(item),
                  }"
                  role="option"
                  :aria-selected="isItemSelected(item)"
                  tabindex="0"
                  @mouseenter="handleItemHover(item)"
                  @focus="handleItemHover(item)"
                  @click.stop="handleItemClick(item)"
                  @keydown.enter.self.prevent="handleItemClick(item)"
                  @keydown.space.self.prevent="handleItemClick(item)"
                >
                  <span class="model-picker-model-icon" aria-hidden="true">
                    <svg
                      v-if="agent === 'agy'"
                      viewBox="0 0 20 20"
                      fill="none"
                      width="15"
                      height="15"
                    >
                      <defs>
                        <linearGradient
                          :id="`agy-model-grad-${instanceId}`"
                          x1="2"
                          y1="17"
                          x2="18"
                          y2="3"
                          gradientUnits="userSpaceOnUse"
                        >
                          <stop offset="0%" stop-color="#4285F4" />
                          <stop offset="45%" stop-color="#34A853" />
                          <stop offset="72%" stop-color="#FBBC05" />
                          <stop offset="100%" stop-color="#EA4335" />
                        </linearGradient>
                      </defs>
                      <path
                        d="M4.2 16.2C6.4 10.6 8.3 4.2 10 4.2C11.7 4.2 13.6 10.6 15.8 16.2C16.2 17.1 15.1 17.4 14.3 16.6C12.8 15.1 11.5 13.6 10 13.6C8.5 13.6 7.2 15.1 5.7 16.6C4.9 17.4 3.8 17.1 4.2 16.2Z"
                        :fill="`url(#agy-model-grad-${instanceId})`"
                      />
                    </svg>
                    <span
                      v-else
                      class="model-picker-agent-svg"
                      :style="{ color: agentIconColor }"
                      v-html="agentIconSvg"
                    />
                  </span>

                  <span class="model-picker-model-main">
                    <span class="model-picker-model-name" :title="item.label">
                      {{ item.label }}
                      <span v-if="item.accentLabel" class="model-picker-accent">
                        {{ item.accentLabel }}
                      </span>
                    </span>
                    <span
                      v-for="badge in item.badges ?? []"
                      :key="badge"
                      class="model-picker-badge"
                      :class="`is-${badge}`"
                    >
                      {{ BADGE_LABELS[badge] }}
                    </span>
                    <span
                      v-if="item.description?.toLowerCase() === 'free'"
                      class="model-picker-free-tag"
                    >
                      {{ item.description }}
                    </span>
                  </span>

                  <span
                    v-if="cacheHintPlacement(item) === 'inline'"
                    class="model-picker-cache-tag"
                    :title="t('webSession.modelSwitchCacheHint')"
                  >
                    {{ t('webSession.modelSwitchCacheTag') }}
                  </span>

                  <n-icon
                    v-if="isItemSelected(item)"
                    class="model-picker-check"
                    size="14"
                    aria-hidden="true"
                  >
                    <CheckmarkOutline />
                  </n-icon>

                  <span
                    v-if="item.description?.toLowerCase() !== 'free' && item.inputPrice"
                    class="model-picker-price"
                  >
                    {{ item.inputPrice }}
                  </span>

                  <button
                    v-if="item.removable"
                    type="button"
                    class="model-picker-remove-btn"
                    :aria-label="t('webSession.removeRecentModel')"
                    @mousedown.prevent.stop
                    @click.stop="handleRemoveClick(item)"
                  >
                    ✕
                  </button>
                </div>
              </div>
            </template>
            <div v-else class="model-picker-empty">
              {{ t('webSession.agyNoMatchingModels') }}
            </div>

            <button
              v-if="allowCustomModel"
              type="button"
              class="model-picker-custom-btn"
              @click.stop="handleCustomModelClick"
            >
              {{ t('webSession.customModel') }}
            </button>
          </div>
        </div>

        <div class="model-picker-effort-pane">
          <div class="model-picker-effort-header">
            <span class="model-picker-effort-title">{{ t('webSession.agyThinkingLevel') }}</span>
            <span
              v-if="previewShortModelName"
              class="model-picker-effort-model"
              :title="previewShortModelName"
            >
              {{ previewShortModelName }}
            </span>
          </div>

          <div
            v-if="previewSupportedEfforts.length > 0"
            class="model-picker-effort-list"
            role="listbox"
          >
            <button
              v-for="effort in previewSupportedEfforts"
              :key="effort"
              type="button"
              class="model-picker-effort-item"
              :class="{
                'is-selected': isEffortSelected(effort),
                'is-suggested': !isEffortSelected(effort) && effort === previewEffort,
              }"
              role="option"
              :aria-selected="isEffortSelected(effort)"
              @click.stop="handleEffortClick(effort)"
            >
              <span class="model-picker-effort-label">
                {{ formatUnifiedEffortLabel(agent, effort) }}
              </span>
              <n-icon
                v-if="isEffortSelected(effort)"
                class="model-picker-check"
                size="14"
                aria-hidden="true"
              >
                <CheckmarkOutline />
              </n-icon>
            </button>
          </div>
          <div v-else-if="activePreviewItem" class="model-picker-effort-empty">
            {{ t('webSession.agyThinkingLevelFixed') }}
          </div>

          <div
            v-if="showPreviewCacheHint || previewDetailMeta.length > 0 || previewDetailDescription"
            class="model-picker-detail-footer"
          >
            <div v-if="showPreviewCacheHint" class="model-picker-cache-hint" role="status">
              {{ t('webSession.modelSwitchCacheHint') }}
            </div>
            <div v-if="previewDetailDescription" class="model-picker-detail-desc">
              {{ previewDetailDescription }}
            </div>
            <div v-if="previewDetailMeta.length > 0" class="model-picker-detail-meta">
              {{ previewDetailMeta.join(' · ') }}
            </div>
          </div>
        </div>
      </div>

      <div class="model-picker-footer">
        <n-tooltip v-if="agent === 'codex'" trigger="hover" :width="260">
          <template #trigger>
            <n-switch
              :value="codexFastMode"
              size="small"
              :loading="codexFastModeUpdating"
              :aria-disabled="codexFastModeUpdating"
              :aria-label="t('webSession.codexFastMode')"
              @update:value="(value: boolean) => emit('update:codexFastMode', value)"
            >
              <template #checked>Fast</template>
              <template #unchecked>Fast</template>
            </n-switch>
          </template>
          {{ t('webSession.codexFastModeHint') }}
        </n-tooltip>

        <n-select
          :value="permissionLevel"
          class="model-picker-permission-select"
          size="small"
          placement="top-end"
          :to="false"
          :disabled="agent === 'pi'"
          :consistent-menu-width="false"
          :options="permissionLevelOptions"
          :aria-label="t('webSession.permissionLevel')"
          :title="t('webSession.permissionLevel')"
          @update:value="handlePermissionUpdate"
        />
      </div>
    </div>
  </n-popover>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import {
  CheckmarkOutline,
  ChevronDownOutline,
  Flash,
  ReloadOutline,
  SearchOutline,
} from '@vicons/ionicons5';
import type { InputInst } from 'naive-ui';
import { useLocale } from '@/composables/useLocale';
import { getAssistantColorByType, getAssistantIconByType } from '@/utils/assistantIcon';
import { formatWebSessionTokenCount } from '@/components/web-session/webSessionContextDisplay';
import type {
  WebSessionAgent,
  WebSessionAgyModelInfo,
  WebSessionCodexModelInfo,
  WebSessionDevinModelInfo,
  WebSessionPiModelInfo,
  WebSessionReasoningEffort,
} from '@/types/models';
import type { WebSessionModelBadge } from './webSessionModelOptions';
import {
  filterUnifiedModelPickerGroups,
  formatShortModelHeaderName,
  formatUnifiedEffortLabel,
  isSameUnifiedModelFamily,
  resolveUnifiedEffortForModel,
  resolveUnifiedSelectionForEffortClick,
  resolveUnifiedSupportedEfforts,
  shouldShowTriggerEffortLabel,
  type UnifiedModelPickerGroup,
  type UnifiedModelPickerItem,
  type UnifiedPickerEffortContext,
} from './webSessionModelPicker';

const BADGE_LABELS: Record<WebSessionModelBadge, string> = {
  new: 'New',
  promo: 'Promotion',
  beta: 'Beta',
};

const props = defineProps<{
  show: boolean;
  isMobile: boolean;
  agent: WebSessionAgent;
  groups: UnifiedModelPickerGroup[];
  selectedModel: string;
  selectedReasoningEffort: WebSessionReasoningEffort;
  triggerModelLabel: string;
  codexModels: WebSessionCodexModelInfo[];
  devinModels: WebSessionDevinModelInfo[];
  piModels: WebSessionPiModelInfo[];
  agyModels: WebSessionAgyModelInfo[];
  agyDefaultModel?: string;
  agyDefaultEffort?: WebSessionReasoningEffort;
  allowCustomModel: boolean;
  showReloadButton: boolean;
  modelReloading: boolean;
  authRequired: boolean;
  authConflict: boolean;
  authStateResetting: boolean;
  codexFastMode: boolean;
  codexFastModeUpdating: boolean;
  permissionLevel: 'default' | 'elevated' | 'yolo';
  permissionLevelOptions: Array<{
    label: string;
    value: string;
  }>;
}>();

const emit = defineEmits<{
  (e: 'update:show', value: boolean): void;
  (e: 'select', payload: { model: string; reasoningEffort: WebSessionReasoningEffort }): void;
  (e: 'openCustomModel'): void;
  (e: 'removeItem', payload: { value: string; modelId: string; kind: 'recent' | 'custom' }): void;
  (e: 'reloadModels'): void;
  (e: 'resetAuthState'): void;
  (e: 'update:codexFastMode', value: boolean): void;
  (e: 'update:permissionLevel', value: 'default' | 'elevated' | 'yolo'): void;
}>();

const { t } = useLocale();
const instanceId = Math.random().toString(36).slice(2, 8);
const triggerRef = ref<HTMLButtonElement | null>(null);
const searchInputRef = ref<InputInst | null>(null);
const searchQuery = ref('');
const searchFocused = ref(false);
const searchComposing = ref(false);
const previewModelKey = ref('');

const effortCtx = computed<UnifiedPickerEffortContext>(() => ({
  agent: props.agent,
  codexModels: props.codexModels,
  devinModels: props.devinModels,
  piModels: props.piModels,
  agyModels: props.agyModels,
  agyDefaultModel: props.agyDefaultModel,
  agyDefaultEffort: props.agyDefaultEffort,
}));

const fallbackAgentLabel = computed(() => {
  switch (props.agent) {
    case 'claude':
      return 'Claude';
    case 'pi':
      return 'Pi';
    case 'devin':
      return 'Devin';
    case 'agy':
      return 'Antigravity';
    default:
      return 'Codex';
  }
});

const agentIconType = computed(() => (props.agent === 'claude' ? 'claude-code' : props.agent));
const agentIconSvg = computed(() => getAssistantIconByType(agentIconType.value));
const agentIconColor = computed(() => getAssistantColorByType(agentIconType.value));

const searchPlaceholder = computed(() =>
  props.agent === 'codex'
    ? t('webSession.modelEffortSearchPlaceholder')
    : props.agent === 'pi'
      ? t('webSession.modelSearchPlaceholder')
      : t('webSession.agyModelSearchPlaceholder')
);

const allItems = computed(() => props.groups.flatMap(group => group.items));

const filteredGroups = computed(() =>
  filterUnifiedModelPickerGroups(props.groups, searchQuery.value)
);

const filteredItems = computed(() => filteredGroups.value.flatMap(group => group.items));

const effectiveSelectedModel = computed(() => {
  const current = props.selectedModel.trim();
  if (current) {
    return current;
  }
  if (props.agent === 'agy') {
    return (
      props.agyDefaultModel?.trim() ||
      props.agyModels.find(item => item.model.trim())?.model.trim() ||
      ''
    );
  }
  return allItems.value[0]?.modelId || '';
});

const effectiveSelectedEffort = computed<WebSessionReasoningEffort>(() => {
  if (props.agent === 'agy' || props.agent === 'devin') {
    return resolveUnifiedEffortForModel(
      effortCtx.value,
      effectiveSelectedModel.value,
      props.selectedReasoningEffort
    );
  }
  if (props.agent === 'claude' && props.selectedReasoningEffort === 'xhigh') return 'max';
  return props.selectedReasoningEffort;
});

const triggerEffortLabel = computed(() =>
  effectiveSelectedEffort.value !== 'default'
    ? formatUnifiedEffortLabel(props.agent, effectiveSelectedEffort.value)
    : ''
);

const showTriggerEffort = computed(() =>
  shouldShowTriggerEffortLabel(props.triggerModelLabel, triggerEffortLabel.value)
);

const activePreviewItem = computed<UnifiedModelPickerItem | null>(() => {
  const items = filteredItems.value;
  if (previewModelKey.value) {
    const preview = items.find(item => item.key === previewModelKey.value);
    if (preview) {
      return preview;
    }
  }
  const selectedMatch = items.find(item => isItemSelected(item));
  if (selectedMatch) {
    return selectedMatch;
  }
  const familyMatch = items.find(item =>
    isSameUnifiedModelFamily(effortCtx.value, item.modelId, effectiveSelectedModel.value)
  );
  return familyMatch ?? items[0] ?? null;
});

const activePreviewModelId = computed(() => activePreviewItem.value?.modelId ?? '');

const previewShortModelName = computed(() => {
  const item = activePreviewItem.value;
  if (!item) {
    return '';
  }
  return formatShortModelHeaderName(props.agent, item.label, item.modelId);
});

const previewSupportedEfforts = computed(() =>
  resolveUnifiedSupportedEfforts(effortCtx.value, activePreviewModelId.value)
);

function isRecentItem(item: UnifiedModelPickerItem): boolean {
  return item.removeKind === 'recent' || item.encodedEffort !== undefined;
}

function cacheHintPlacement(item: UnifiedModelPickerItem): 'inline' | 'preview' | null {
  const current = effectiveSelectedModel.value;
  if (
    props.agent !== 'codex' ||
    !current ||
    item.modelId.trim().toLowerCase() === current.toLowerCase()
  ) {
    return null;
  }
  // Show the hint on the row when selecting it can skip the preview.
  if ((props.isMobile && isRecentItem(item)) || item.detail?.efforts?.length === 0) {
    return 'inline';
  }
  return 'preview';
}

const showPreviewCacheHint = computed(
  () => activePreviewItem.value && cacheHintPlacement(activePreviewItem.value) === 'preview'
);

const previewEffort = computed(() => {
  const item = activePreviewItem.value;
  // Devin recent rows identify a specific effort variant by its model ID.
  const preferVariant = props.agent === 'devin' && item && isRecentItem(item);
  const preferred = preferVariant
    ? 'default'
    : (item?.encodedEffort ?? effectiveSelectedEffort.value);
  return resolveUnifiedEffortForModel(effortCtx.value, activePreviewModelId.value, preferred);
});

const previewDetailDescription = computed(
  () => activePreviewItem.value?.detail?.description?.trim() || ''
);

const previewDetailMeta = computed(() => {
  const detail = activePreviewItem.value?.detail;
  if (!detail) {
    return [];
  }
  const costLabel =
    detail.cost && ['free', 'promotion'].includes(detail.cost.toLowerCase())
      ? detail.cost[0].toUpperCase() + detail.cost.slice(1).toLowerCase()
      : detail.cost;
  return [
    costLabel,
    detail.contextTokens
      ? t('webSession.modelDetailContext', {
          count: formatWebSessionTokenCount(detail.contextTokens),
        })
      : '',
    detail.outputTokens
      ? t('webSession.modelDetailOutput', {
          count: formatWebSessionTokenCount(detail.outputTokens),
        })
      : '',
  ].filter(Boolean) as string[];
});

function isItemSelected(item: UnifiedModelPickerItem): boolean {
  if (item.encodedEffort) {
    return (
      item.modelId === effectiveSelectedModel.value &&
      item.encodedEffort === effectiveSelectedEffort.value
    );
  }
  return isSameUnifiedModelFamily(effortCtx.value, item.modelId, effectiveSelectedModel.value);
}

function isItemPreviewed(item: UnifiedModelPickerItem): boolean {
  return activePreviewItem.value?.key === item.key;
}

function isEffortSelected(effort: WebSessionReasoningEffort): boolean {
  if (activePreviewItem.value && isRecentItem(activePreviewItem.value)) {
    return effort === previewEffort.value;
  }
  return (
    isSameUnifiedModelFamily(
      effortCtx.value,
      activePreviewModelId.value,
      effectiveSelectedModel.value
    ) && effort === effectiveSelectedEffort.value
  );
}

watch(
  () => props.show,
  open => {
    if (open) {
      searchQuery.value = '';
      previewModelKey.value = '';
      if (!props.isMobile) {
        nextTick(() => {
          searchInputRef.value?.focus();
        });
      }
      return;
    }
    searchFocused.value = false;
    searchComposing.value = false;
    searchQuery.value = '';
  }
);

function handleTriggerClick() {
  emit('update:show', !props.show);
}

function handleClickOutside(event: MouseEvent) {
  if (!props.show) {
    return;
  }
  const target = event.target as Node | null;
  if (target && triggerRef.value?.contains(target)) {
    return;
  }
  emit('update:show', false);
}

function handleEscape(event: KeyboardEvent) {
  if (event.isComposing || searchComposing.value) {
    return;
  }
  emit('update:show', false);
}

function handleSearchFocus() {
  searchFocused.value = true;
}

function handleSearchBlur() {
  searchFocused.value = false;
  searchComposing.value = false;
}

function handleSearchCompositionStart() {
  searchFocused.value = true;
  searchComposing.value = true;
}

function handleSearchCompositionEnd() {
  searchComposing.value = false;
}

function handleItemHover(item: UnifiedModelPickerItem) {
  if (isRecentItem(item)) {
    previewModelKey.value = item.key;
  }
}

function handleItemClick(item: UnifiedModelPickerItem) {
  previewModelKey.value = item.key;
  if (!isRecentItem(item) && previewSupportedEfforts.value.length > 0) {
    return;
  }
  emit('select', {
    model: item.modelId,
    reasoningEffort: item.encodedEffort ?? previewEffort.value,
  });
  emit('update:show', false);
}

function handleEffortClick(effort: WebSessionReasoningEffort) {
  const targetModel = activePreviewModelId.value;
  if (!targetModel) {
    return;
  }
  const selection = resolveUnifiedSelectionForEffortClick(effortCtx.value, targetModel, effort);
  emit('select', selection);
  emit('update:show', false);
}

function handleRemoveClick(item: UnifiedModelPickerItem) {
  emit('removeItem', {
    value: item.value,
    modelId: item.modelId,
    kind: item.removeKind ?? 'recent',
  });
}

function handleCustomModelClick() {
  emit('update:show', false);
  emit('openCustomModel');
}

function handlePermissionUpdate(value: string) {
  if (value === 'default' || value === 'elevated' || value === 'yolo') {
    emit('update:permissionLevel', value);
  }
}
</script>

<style scoped>
.model-picker-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  height: 28px;
  max-width: 240px;
  padding: 0 8px 0 10px;
  border: 1px solid var(--n-border-color);
  border-radius: min(var(--ck-radius, 4px), 6px);
  background: var(--n-color);
  color: var(--n-text-color-1);
  font-size: 14px;
  line-height: 1;
  cursor: pointer;
  flex-shrink: 0;
  transition:
    border-color 0.16s ease,
    background-color 0.16s ease;
}

.model-picker-trigger:hover,
.model-picker-trigger.is-open {
  border-color: var(--n-primary-color-hover, var(--n-primary-color));
}

.model-picker-trigger.is-mobile {
  width: 100%;
  max-width: none;
}

.model-picker-trigger:has(.model-picker-fast-icon) {
  padding-left: 7px;
}

.model-picker-trigger-label {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  overflow: hidden;
}

.model-picker-trigger-model {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 500;
}

.model-picker-fast-icon {
  flex-shrink: 0;
  margin-right: 2px;
  color: var(--n-primary-color);
}

.model-picker-trigger-effort {
  flex-shrink: 0;
  margin-left: 6px;
  color: var(--n-text-color-3);
  font-size: 12px;
  font-weight: 500;
}

.model-picker-trigger-chevron {
  flex-shrink: 0;
  color: var(--n-text-color-3);
  transition: transform 0.16s ease;
}

.model-picker-trigger.is-open .model-picker-trigger-chevron {
  transform: rotate(180deg);
}

.model-picker-panel {
  width: min(468px, calc(100vw - 24px)) !important;
  min-width: min(444px, calc(100vw - 24px)) !important;
  max-width: calc(100vw - 24px) !important;
  background: var(--n-popover-color, var(--n-color-modal, #ffffff));
  color: var(--n-text-color-1);
  border: 1px solid var(--n-border-color);
  border-radius: 10px;
  box-shadow: var(--n-box-shadow-2, 0 8px 28px rgba(0, 0, 0, 0.14));
  overflow: hidden;
}

.model-picker-panel.is-mobile {
  width: min(360px, calc(100vw - 24px)) !important;
  min-width: min(320px, calc(100vw - 24px)) !important;
}

.model-picker-body {
  display: grid;
  grid-template-columns: minmax(248px, 1fr) 176px;
  min-height: 224px;
}

.model-picker-panel.is-mobile .model-picker-body {
  grid-template-columns: 1fr;
  min-height: 0;
}

.model-picker-models-pane {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border-right: 1px solid var(--n-divider-color);
}

.model-picker-panel.is-mobile .model-picker-models-pane {
  border-right: none;
  border-bottom: 1px solid var(--n-divider-color);
}

.model-picker-search-header {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 40px;
  padding: 0 8px;
  border-bottom: 1px solid var(--n-divider-color);
  transition: border-color 0.16s ease;
}

.model-picker-search-header.is-focused {
  border-bottom-color: var(--n-primary-color);
}

.model-picker-search-header :deep(.n-input),
.model-picker-search-header :deep(.n-input.n-input--focus) {
  flex: 1;
  min-width: 0;
  background-color: transparent;
  --n-height: 28px !important;
  --n-font-size: 13px !important;
  --n-padding-left: 4px !important;
  --n-padding-right: 4px !important;
}

.model-picker-reload-btn {
  flex: 0 0 24px;
  width: 24px;
  height: 24px;
  padding: 0;
}

.model-picker-auth-notice {
  margin: 8px 8px 0;
}

.model-picker-model-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 312px;
  padding: 6px;
  overflow-y: auto;
}

.model-picker-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.model-picker-group + .model-picker-group {
  margin-top: 6px;
}

.model-picker-group-label {
  padding: 2px 8px 3px;
  color: var(--n-text-color-3);
  font-size: 11px;
  font-weight: 500;
  line-height: 1.2;
}

.model-picker-model-item {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 32px;
  padding: 0 8px;
  border-radius: 6px;
  color: var(--n-text-color-1);
  font-size: 13px;
  line-height: 1.3;
  cursor: pointer;
  user-select: none;
  transition: background-color 0.12s ease;
}

.model-picker-model-item:hover,
.model-picker-model-item.is-previewed {
  background: var(--n-option-color-pending, rgba(128, 128, 128, 0.1));
}

.model-picker-model-item.is-selected {
  font-weight: 500;
}

.model-picker-model-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 16px;
  height: 16px;
}

.model-picker-agent-svg {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
}

.model-picker-agent-svg :deep(svg) {
  width: 14px !important;
  height: 14px !important;
}

.model-picker-model-main {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  flex: 1;
}

.model-picker-model-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.model-picker-accent {
  margin-left: 4px;
  color: var(--n-primary-color);
  font-size: 12px;
  font-weight: 500;
}

.model-picker-badge {
  flex-shrink: 0;
  padding: 1px 4px;
  border: 1px solid;
  border-radius: 4px;
  font-size: 10px;
  line-height: 13px;
}

.model-picker-badge.is-new {
  border-color: color-mix(in srgb, var(--n-success-color) 45%, transparent);
  color: var(--n-success-color);
}

.model-picker-badge.is-promo {
  border-color: color-mix(in srgb, var(--n-info-color) 45%, transparent);
  color: var(--n-info-color);
}

.model-picker-badge.is-beta {
  border-color: color-mix(in srgb, var(--n-warning-color) 45%, transparent);
  color: var(--n-warning-color);
}

.model-picker-free-tag {
  flex-shrink: 0;
  padding: 1px 4px;
  border: 1px solid color-mix(in srgb, var(--n-success-color) 45%, transparent);
  border-radius: 4px;
  color: var(--n-success-color);
  font-size: 10px;
  line-height: 13px;
}

.model-picker-price {
  flex-shrink: 0;
  color: var(--n-text-color-3);
  font-size: 11px;
  line-height: 1;
}

.model-picker-check {
  flex-shrink: 0;
  color: var(--n-text-color-2);
}

.model-picker-remove-btn {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--n-text-color-3);
  font-size: 11px;
  cursor: pointer;
}

.model-picker-remove-btn:hover {
  color: var(--n-error-color);
  background: color-mix(in srgb, var(--n-error-color) 12%, transparent);
}

.model-picker-custom-btn {
  display: flex;
  align-items: center;
  width: 100%;
  height: 30px;
  margin-top: 4px;
  padding: 0 8px;
  border: none;
  border-top: 1px solid var(--n-divider-color);
  border-radius: 0 0 6px 6px;
  background: transparent;
  color: var(--n-text-color-3);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}

.model-picker-custom-btn:hover {
  color: var(--n-text-color-1);
  background: var(--n-option-color-pending, rgba(128, 128, 128, 0.1));
}

.model-picker-empty {
  padding: 16px 8px;
  color: var(--n-text-color-3);
  font-size: 12px;
  text-align: center;
}

.model-picker-effort-pane {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.model-picker-effort-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 40px;
  padding: 0 12px;
  border-bottom: 1px solid var(--n-divider-color);
}

.model-picker-effort-title {
  flex-shrink: 0;
  color: var(--n-text-color-2);
  font-size: 12px;
  font-weight: 500;
}

.model-picker-effort-model {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--n-text-color-3);
  font-size: 11px;
}

.model-picker-effort-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 6px;
}

.model-picker-panel.is-mobile .model-picker-effort-list {
  flex-direction: row;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px 10px;
}

.model-picker-effort-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--n-text-color-1);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  transition: background-color 0.12s ease;
}

.model-picker-panel.is-mobile .model-picker-effort-item {
  width: auto;
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--n-border-color);
}

.model-picker-effort-item:hover {
  background: var(--n-option-color-pending, rgba(128, 128, 128, 0.1));
}

.model-picker-effort-item.is-selected {
  font-weight: 500;
  background: var(--n-option-color-pending, rgba(128, 128, 128, 0.08));
}

.model-picker-effort-item.is-suggested .model-picker-effort-label {
  color: var(--n-primary-color);
}

.model-picker-effort-empty {
  padding: 16px 12px;
  color: var(--n-text-color-3);
  font-size: 12px;
  line-height: 1.45;
}

.model-picker-detail-footer {
  margin-top: auto;
  padding: 8px 12px 10px;
  border-top: 1px solid var(--n-divider-color);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.model-picker-detail-desc {
  color: var(--n-text-color-2);
  font-size: 11px;
  line-height: 1.4;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.model-picker-detail-meta {
  color: var(--n-text-color-3);
  font-size: 11px;
  line-height: 1.35;
}

.model-picker-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 10px;
  border-top: 1px solid var(--n-divider-color);
}

.model-picker-cache-tag {
  flex-shrink: 0;
  color: var(--n-text-color-2);
  font-size: 11px;
}

.model-picker-cache-hint {
  color: var(--n-text-color-2);
  font-size: 11px;
  line-height: 1.4;
  text-wrap: balance;
}

.model-picker-permission-select {
  width: 150px;
  margin-left: auto;
}

.model-picker-permission-select :deep(.n-base-selection-label) {
  font-size: 12px;
}
</style>
