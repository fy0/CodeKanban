<template>
  <div v-if="redirectingToWorkspace" class="project-entry-loading">
    <n-spin size="medium" />
  </div>
  <ProjectBrowser v-else mode="page" />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ProjectBrowser from '@/components/project/ProjectBrowser.vue';
import { useProjectStore } from '@/stores/project';

const route = useRoute();
const router = useRouter();
const projectStore = useProjectStore();

const isExplicitListView = computed(
  () => route.path === '/projects' || route.query.view === 'all'
);
const redirectingToWorkspace = ref(!isExplicitListView.value);
let isUnmounted = false;
let redirectSequence = 0;

async function maybeRedirectToWorkspace() {
  const currentSequence = ++redirectSequence;
  if (isExplicitListView.value || route.path !== '/') {
    redirectingToWorkspace.value = false;
    return;
  }

  redirectingToWorkspace.value = true;
  try {
    if (projectStore.projects.length === 0) {
      await projectStore.fetchProjects({ silent: true });
    }
    if (
      isUnmounted ||
      currentSequence !== redirectSequence ||
      isExplicitListView.value ||
      route.path !== '/'
    ) {
      return;
    }
    const targetProject = projectStore.recentProjects[0] ?? projectStore.projects[0];
    if (targetProject) {
      await router.replace({ name: 'project', params: { id: targetProject.id } });
      return;
    }
  } catch (error) {
    console.warn('[ProjectList] Failed to auto-open latest project workspace:', error);
  }
  if (!isUnmounted && currentSequence === redirectSequence) {
    redirectingToWorkspace.value = false;
  }
}

onMounted(() => {
  void maybeRedirectToWorkspace();
});

onBeforeUnmount(() => {
  isUnmounted = true;
  redirectSequence += 1;
});

watch(
  () => [route.path, route.query.view] as const,
  () => {
    void maybeRedirectToWorkspace();
  }
);
</script>

<style scoped>
.project-entry-loading {
  min-height: 100dvh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--app-canvas, var(--app-body-color, #f7f8fa));
}
</style>
