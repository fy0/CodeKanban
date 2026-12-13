import { computed, onScopeDispose, ref, watch, type Ref } from 'vue';
import type { webSessionApi } from '@/api/webSession';
import type { WebSessionSummary } from '@/types/models';
import {
  mergeWebSessionSidebarSearchPage,
  normalizeWebSessionSidebarSearchQuery,
} from './webSessionSidebarSearch';
import {
  resolveWebSessionSidebarProjectIds,
  resolveWebSessionSidebarProjectIdsKey,
  type WebSessionSidebarScope,
} from './webSessionSidebarScope';

type SidebarSearchState = {
  items: WebSessionSummary[];
  scanned: number;
  total: number;
  loading: boolean;
  done: boolean;
  error: boolean;
};

function createSidebarSearchState(loading = false): SidebarSearchState {
  return {
    items: [],
    scanned: 0,
    total: 0,
    loading,
    done: false,
    error: false,
  };
}

export function useWebSessionSidebarSearch(options: {
  currentProjectId: () => string;
  projectIds: () => string[];
  scope: Readonly<Ref<WebSessionSidebarScope>>;
  query: Readonly<Ref<string>>;
  includeArchived: Readonly<Ref<boolean>>;
  includeBody: Readonly<Ref<boolean>>;
  messagesOnly: Readonly<Ref<boolean>>;
  search: typeof webSessionApi.search;
}) {
  const { scope, query, includeArchived, includeBody, messagesOnly, search } = options;
  const sidebarProjectIdsToLoad = computed(() => [
    ...new Set([options.currentProjectId(), ...options.projectIds()].filter(Boolean)),
  ]);
  const sidebarVisibleProjectIds = computed(() =>
    resolveWebSessionSidebarProjectIds({
      scope: scope.value,
      currentProjectId: options.currentProjectId(),
      allProjectIds: sidebarProjectIdsToLoad.value,
    })
  );
  // Changing tabs can reorder projects without changing the search scope.
  const scopeKey = computed(() =>
    resolveWebSessionSidebarProjectIdsKey({
      scope: scope.value,
      projectIds: sidebarVisibleProjectIds.value,
    })
  );
  const normalizedSidebarSearchQuery = computed(() =>
    normalizeWebSessionSidebarSearchQuery(query.value)
  );
  const sidebarSearchState = ref(createSidebarSearchState());
  let timer: ReturnType<typeof setTimeout> | undefined;
  let controller: AbortController | undefined;

  function cancel() {
    clearTimeout(timer);
    controller?.abort();
    controller = undefined;
  }

  async function loadSidebarSearch() {
    cancel();
    const request = {
      projectIds: [...sidebarVisibleProjectIds.value],
      query: normalizedSidebarSearchQuery.value,
      includeArchived: includeArchived.value,
      includeBody: includeBody.value,
      messagesOnly: messagesOnly.value,
      scanLimit: 100,
    };
    if (!request.query || !request.projectIds.length) {
      sidebarSearchState.value = createSidebarSearchState();
      return;
    }
    sidebarSearchState.value = createSidebarSearchState(true);
    controller = new AbortController();
    const { signal } = controller;
    try {
      let cursor = '';
      while (true) {
        const result = await search({ ...request, cursor }, { signal });
        if (signal.aborted) return;
        const done = result.done || !result.nextCursor;
        const previous = sidebarSearchState.value;
        sidebarSearchState.value = {
          items: mergeWebSessionSidebarSearchPage(previous.items, result.items),
          scanned: previous.scanned + result.scanned,
          total: result.total,
          loading: !done,
          done,
          error: false,
        };
        if (done) return;
        cursor = result.nextCursor ?? '';
      }
    } catch (error) {
      if (signal.aborted) return;
      sidebarSearchState.value = {
        ...sidebarSearchState.value,
        loading: false,
        done: true,
        error: true,
      };
      console.error('[Web Session] Failed to search sidebar sessions', error);
    } finally {
      if (controller?.signal === signal) controller = undefined;
    }
  }

  watch(
    [normalizedSidebarSearchQuery, includeArchived, includeBody, messagesOnly, scopeKey],
    () => {
      cancel();
      const active = !!normalizedSidebarSearchQuery.value;
      sidebarSearchState.value = createSidebarSearchState(active);
      if (active) timer = setTimeout(loadSidebarSearch, 300);
    }
  );
  onScopeDispose(cancel);

  return {
    sidebarProjectIdsToLoad,
    sidebarVisibleProjectIds,
    normalizedSidebarSearchQuery,
    sidebarSearchState,
    loadSidebarSearch,
  };
}
