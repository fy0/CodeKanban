<template>
  <n-icon :size="size" class="file-entry-icon" :style="{ color: meta.color }">
    <component :is="iconComponent" />
  </n-icon>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import {
  CodeSlashOutline,
  DocumentTextOutline,
  FolderOpenOutline,
  FolderOutline,
  ImageOutline,
  LinkOutline,
  LogoCss3,
  LogoJavascript,
  LogoMarkdown,
  LogoPython,
  MusicalNotesOutline,
  ReaderOutline,
  SettingsOutline,
  TerminalOutline,
  VideocamOutline,
} from '@vicons/ionicons5';
import { resolveFileVisualMeta } from '@/components/files/fileIconResolver';

const props = withDefaults(
  defineProps<{
    path: string;
    kind?: 'file' | 'directory' | 'symlink';
    previewKind?: string;
    expanded?: boolean;
    size?: number;
  }>(),
  {
    kind: 'file',
    previewKind: undefined,
    expanded: false,
    size: 16,
  }
);

const meta = computed(() =>
  resolveFileVisualMeta(props.path, {
    kind: props.kind,
    previewKind: props.previewKind,
    expanded: props.expanded,
  })
);

const iconComponent = computed(() => {
  switch (meta.value.category) {
    case 'folder':
      return FolderOutline;
    case 'folder-open':
      return FolderOpenOutline;
    case 'symlink':
      return LinkOutline;
    case 'image':
      return ImageOutline;
    case 'audio':
      return MusicalNotesOutline;
    case 'video':
      return VideocamOutline;
    case 'pdf':
      return ReaderOutline;
    case 'markdown':
      return LogoMarkdown;
    case 'javascript':
      return LogoJavascript;
    case 'python':
      return LogoPython;
    case 'style':
      return LogoCss3;
    case 'shell':
      return TerminalOutline;
    case 'config':
      return SettingsOutline;
    case 'typescript':
    case 'vue':
    case 'go':
    case 'rust':
    case 'markup':
    case 'sql':
    case 'cfamily':
      return CodeSlashOutline;
    default:
      return DocumentTextOutline;
  }
});
</script>

<style scoped>
.file-entry-icon {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
</style>
