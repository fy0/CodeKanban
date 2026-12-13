<template>
  <n-modal
    v-model:show="visible"
    preset="card"
    class="project-icon-dialog"
    :title="t('project.customizeIcon')"
    :style="{ width: 'min(360px, calc(100vw - 32px))' }"
    :bordered="false"
    @after-leave="emit('close')"
  >
    <div class="icon-editor">
      <div class="icon-preview">
        <ProjectSidebarIcon :badge="badge" :icon="invalid ? undefined : draft" />
        <span :title="name">{{ name }}</span>
      </div>
      <div class="icon-controls">
        <n-input
          class="icon-text-input"
          :value="image ? '' : draft"
          :placeholder="t('project.iconPlaceholder')"
          :aria-label="t('project.iconPlaceholder')"
          :status="invalid ? 'error' : undefined"
          :disabled="loading"
          clearable
          @update:value="selectIcon"
          @keydown.enter="handleEnter"
        />
        <n-button :loading="loading" @click="fileInput?.click()">
          {{ t('project.chooseIconImage') }}
        </n-button>
        <input
          ref="fileInput"
          type="file"
          accept="image/png,image/jpeg,image/webp"
          hidden
          @change="chooseImage"
        />
      </div>
      <n-text v-if="invalid || imageError" type="error" role="alert" class="icon-hint">
        {{ t(imageError ? 'project.iconImageError' : 'project.iconTextError') }}
      </n-text>
      <div class="icon-presets">
        <button
          v-for="icon in presets"
          :key="icon"
          type="button"
          :aria-pressed="draft === icon"
          :disabled="loading"
          @click="selectIcon(icon)"
        >
          {{ icon }}
        </button>
      </div>
      <n-text depth="3" class="icon-hint">{{ t('project.iconLocalHint') }}</n-text>
    </div>
    <template #footer>
      <div class="icon-controls">
        <n-button text :disabled="loading || (!draft && !imageError)" @click="selectIcon('')">
          {{ t('project.automaticIcon') }}
        </n-button>
        <n-button style="margin-left: auto" @click="visible = false">
          {{ t('common.cancel') }}
        </n-button>
        <n-button type="primary" :disabled="!canSave" @click="save">
          {{ t('common.save') }}
        </n-button>
      </div>
    </template>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useLocale } from '@/composables/useLocale';
import type { ProjectBadge } from '@/utils/projectBadge';
import ProjectSidebarIcon from './ProjectSidebarIcon.vue';
import { isProjectIconImage, projectIconKind, readProjectIcon } from './projectSidebarIcon';

const props = defineProps<{ name: string; badge?: ProjectBadge; icon?: string }>();
const emit = defineEmits<{ close: []; save: [icon: string] }>();
const { t } = useLocale();
const presets = [
  '🚀',
  '💡',
  '🧩',
  '🛠️',
  '📦',
  '💻',
  '🎨',
  '📚',
  '🌱',
  '🐳',
  '🦊',
  '🐱',
  '⭐',
  '🔥',
  '⚡',
  '🎯',
];
const visible = ref(true);
const draft = ref(props.icon ?? '');
const image = computed(() => isProjectIconImage(draft.value));
const invalid = computed(() => projectIconKind(draft.value) === 'invalid');
const fileInput = ref<HTMLInputElement>();
const loading = ref(false);
const imageError = ref(false);
const canSave = computed(() => !loading.value && !invalid.value && !imageError.value);

function selectIcon(value: string) {
  imageError.value = false;
  draft.value = value.trim();
}

async function chooseImage() {
  const input = fileInput.value;
  const file = input?.files?.[0];
  if (!input || !file) return;
  input.value = '';
  loading.value = true;
  try {
    selectIcon(await readProjectIcon(file));
  } catch {
    imageError.value = true;
  } finally {
    loading.value = false;
  }
}

function handleEnter(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  event.preventDefault();
  save();
}

function save() {
  if (!canSave.value) return;
  emit('save', draft.value);
  visible.value = false;
}
</script>

<style scoped>
.icon-editor {
  display: grid;
  gap: 12px;
}

.icon-controls,
.icon-preview {
  display: flex;
  align-items: center;
  gap: 8px;
}

.icon-preview {
  min-width: 0;
  padding: 10px;
  background: var(--app-surface-sunken);
  border-radius: 6px;
  font: 400 13px / 16px var(--ck-font, system-ui, sans-serif);
}

.icon-preview span:last-child {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.icon-text-input {
  min-width: 0;
}

.icon-presets {
  display: grid;
  grid-template-columns: repeat(8, minmax(0, 1fr));
  gap: 4px;
}

.icon-presets button {
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  font-size: 18px;
  line-height: 32px;
  cursor: pointer;
}

.icon-presets button:hover {
  background: var(--app-surface-hover);
}

.icon-presets button[aria-pressed='true'],
.icon-presets button:focus-visible {
  background: var(--app-accent-soft);
  outline: 1px solid var(--app-accent);
}

.icon-hint {
  font-size: 12px;
}
</style>
