import {
  computed,
  nextTick,
  onMounted,
  onScopeDispose,
  onUpdated,
  ref,
  toValue,
  watch,
  type MaybeRefOrGetter,
  type Ref,
} from 'vue';
import { NInput } from 'naive-ui';
import { webSessionApi, type SessionConversationSearchMatch } from '@/api/webSession';
import type { WebSessionBlock } from '@/stores/webSession';
import {
  countWebSessionConversationSearchOccurrences,
  findWebSessionConversationSearchMatches,
  isWebSessionConversationSearchKindEnabled,
  matchesWebSessionConversationSearchTarget,
  mergeWebSessionConversationSearchMatches,
  resolveWebSessionConversationSearchMatchIndex,
  shouldHandleWebSessionConversationSearchShortcut,
  type WebSessionConversationSearchFilters,
  type WebSessionConversationSearchMatch,
} from '@/components/web-session/webSessionConversationSearch';

const REMOTE_SEARCH_DELAY_MS = 400;

type Translate = (key: string) => string;
type SearchSession = {
  id: string;
  projectId: string;
};

export type WebSessionConversationSearchOptions = {
  currentSession: Readonly<Ref<SearchSession | null>>;
  visibleBlocks: Readonly<Ref<WebSessionBlock[]>>;
  allBlocks: Readonly<Ref<WebSessionBlock[]>>;
  includeRemoteMatch?: (match: SessionConversationSearchMatch) => boolean;
  isActive: MaybeRefOrGetter<boolean>;
  translate: Translate;
  onOpen: () => void;
  loadEarlierHistory: (sessionId: string) => Promise<boolean>;
  scrollToBlock: (blockKey: string, highlight?: HTMLElement) => void;
  getBlockElement?: (blockKey: string) => HTMLElement | undefined;
  countOccurrences?: (block: WebSessionBlock, query: string) => number;
};

export function useWebSessionConversationSearch({
  currentSession,
  visibleBlocks,
  allBlocks,
  includeRemoteMatch,
  isActive,
  translate,
  onOpen,
  loadEarlierHistory,
  scrollToBlock,
  getBlockElement,
  countOccurrences = countWebSessionConversationSearchOccurrences,
}: WebSessionConversationSearchOptions) {
  const inputRef = ref<InstanceType<typeof NInput> | null>(null);
  const openState = ref(false);
  const query = ref('');
  const filters = ref<WebSessionConversationSearchFilters>({
    user: true,
    assistant: true,
    tools: false,
    system: false,
  });
  const remoteMatches = ref<SessionConversationSearchMatch[]>([]);
  const currentIndex = ref(0);
  const remoteLoading = ref(false);
  const remoteError = ref(false);
  let requestVersion = 0;
  let abortController: AbortController | null = null;
  let searchTimer: number | null = null;
  let locateVersion = 0;
  let activeHighlight: HTMLElement | null = null;

  type IndexedVisibleBlock = {
    block: WebSessionBlock;
    index: number;
  };

  function appendIndexedBlock(
    map: Map<string, IndexedVisibleBlock[]>,
    key: string | undefined,
    entry: IndexedVisibleBlock
  ) {
    if (!key) {
      return;
    }
    let list = map.get(key);
    if (!list) {
      list = [];
      map.set(key, list);
    }
    list.push(entry);
  }

  const visibleBlockIndex = computed(() => {
    const byId = new Map<string, IndexedVisibleBlock[]>();
    const byToolId = new Map<string, IndexedVisibleBlock[]>();
    const byCommandGroupId = new Map<string, IndexedVisibleBlock[]>();
    const byOrderKind = new Map<string, IndexedVisibleBlock[]>();
    const list = visibleBlocks.value;
    for (let index = 0; index < list.length; index += 1) {
      const block = list[index]!;
      const entry: IndexedVisibleBlock = { block, index };
      appendIndexedBlock(byId, block.id, entry);
      appendIndexedBlock(byId, block.interactionResponse?.id, entry);
      appendIndexedBlock(byToolId, block.tool?.id, entry);
      appendIndexedBlock(byCommandGroupId, block.tool?.commandGroup?.id, entry);
      const groupItems = block.payload?.groupItems;
      if (Array.isArray(groupItems)) {
        for (const item of groupItems) {
          if (!item || typeof item !== 'object') {
            continue;
          }
          const groupedToolId = String((item as { toolId?: unknown }).toolId ?? '').trim();
          appendIndexedBlock(byToolId, groupedToolId, entry);
        }
      }
      appendIndexedBlock(byOrderKind, `${block.orderIndex}\0${block.kind}`, entry);
    }
    return { byId, byToolId, byCommandGroupId, byOrderKind };
  });

  function isThreadCompatible(block: WebSessionBlock, match: WebSessionConversationSearchMatch) {
    return !(
      block.sourceThreadId &&
      match.sourceThreadId &&
      block.sourceThreadId !== match.sourceThreadId
    );
  }

  function getMatchingVisibleBlockBuckets(match: WebSessionConversationSearchMatch) {
    const idx = visibleBlockIndex.value;
    const buckets: Array<IndexedVisibleBlock[] | undefined> = [];
    if (match.id) {
      buckets.push(idx.byId.get(match.id));
    }
    if (match.toolId) {
      buckets.push(idx.byToolId.get(match.toolId));
    }
    if (match.commandGroupId) {
      buckets.push(idx.byCommandGroupId.get(match.commandGroupId));
    }
    buckets.push(idx.byOrderKind.get(`${match.orderIndex}\0${match.kind}`));
    return buckets;
  }

  function findFirstMatchingVisibleBlock(match: WebSessionConversationSearchMatch) {
    let best: IndexedVisibleBlock | null = null;
    for (const bucket of getMatchingVisibleBlockBuckets(match)) {
      if (!bucket) {
        continue;
      }
      for (const entry of bucket) {
        if (best && entry.index >= best.index) {
          break;
        }
        if (isThreadCompatible(entry.block, match)) {
          best = entry;
          break;
        }
      }
    }
    return best?.block ?? null;
  }

  function collectMatchingVisibleBlocks(match: WebSessionConversationSearchMatch) {
    const found: WebSessionBlock[] = [];
    for (const bucket of getMatchingVisibleBlockBuckets(match)) {
      if (!bucket) {
        continue;
      }
      for (const entry of bucket) {
        if (isThreadCompatible(entry.block, match)) {
          found.push(entry.block);
        }
      }
    }
    return found;
  }

  const loadedBlockIds = computed(() => new Set(allBlocks.value.map(block => block.id)));
  const visibleRemoteMatches = computed(() =>
    remoteMatches.value
      .map(match => {
        if (includeRemoteMatch && !includeRemoteMatch(match)) return null;
        const visibleBlock = findFirstMatchingVisibleBlock(match);
        // Keep unloaded history navigable, but never jump to a different row for a hidden hit.
        if (!visibleBlock) return loadedBlockIds.value.has(match.id) ? null : match;
        // Loaded dialogue is authoritative, including source-only Markdown hits.
        if (visibleBlock.kind === 'user' || visibleBlock.kind === 'assistant') return null;
        // Compacted tools can omit the historical metadata that matched remotely.
        return {
          ...match,
          id: visibleBlock.id,
          orderIndex: visibleBlock.orderIndex,
          kind: visibleBlock.kind,
          toolId: visibleBlock.tool?.id,
          commandGroupId: visibleBlock.tool?.commandGroup?.id,
        };
      })
      .filter((match): match is SessionConversationSearchMatch => match !== null)
  );
  const normalizedQuery = computed(() => String(query.value ?? '').trim());
  const localMatches = computed(() =>
    findWebSessionConversationSearchMatches(
      visibleBlocks.value,
      normalizedQuery.value,
      filters.value,
      countOccurrences
    )
  );
  const matches = computed(() =>
    mergeWebSessionConversationSearchMatches(
      localMatches.value,
      visibleRemoteMatches.value,
      normalizedQuery.value
    )
  );
  const currentMatch = computed(() => matches.value[currentIndex.value] ?? null);
  const hasPrevious = computed(() => matches.value.length > 1);
  const hasNext = computed(() => matches.value.length > 1);
  const hasNonDefaultFilters = computed(() => {
    const currentFilters = filters.value;
    return (
      !currentFilters.user ||
      !currentFilters.assistant ||
      currentFilters.tools ||
      currentFilters.system
    );
  });
  const resultLabel = computed(() => {
    const total = matches.value.length;
    if (total === 0) {
      if (remoteError.value) {
        return translate('webSession.conversationSearchFailed');
      }
      return remoteLoading.value
        ? translate('webSession.conversationSearchSearching')
        : translate('webSession.conversationSearchNoResults');
    }
    const suffix = remoteLoading.value
      ? ` (${translate('webSession.conversationSearchSearching')})`
      : remoteError.value
        ? ` (${translate('webSession.conversationSearchFailed')})`
        : '';
    return `${currentIndex.value + 1} / ${total}${suffix}`;
  });
  const visibleState = computed(() => {
    const activeMatch = currentMatch.value;
    const state = new Map<string, { match: boolean; active: boolean }>();
    for (const match of matches.value) {
      if ((match.occurrenceIndex ?? 0) > 0) {
        continue;
      }
      for (const block of collectMatchingVisibleBlocks(match)) {
        if (!state.has(block.key)) {
          state.set(block.key, { match: true, active: false });
        }
      }
    }
    if (activeMatch) {
      for (const block of collectMatchingVisibleBlocks(activeMatch)) {
        state.set(block.key, { match: true, active: true });
      }
    }
    return state;
  });

  function clearTimer() {
    if (searchTimer != null && typeof window !== 'undefined') {
      window.clearTimeout(searchTimer);
    }
    searchTimer = null;
  }

  function invalidateRequest() {
    requestVersion += 1;
    abortController?.abort();
    abortController = null;
  }

  function clearRemoteState() {
    invalidateRequest();
    remoteMatches.value = [];
    remoteLoading.value = false;
    remoteError.value = false;
  }

  function open() {
    onOpen();
    openState.value = true;
    void nextTick().then(() => inputRef.value?.focus?.());
  }

  function close() {
    locateVersion += 1;
    clearActiveHighlight();
    openState.value = false;
    query.value = '';
    filters.value = {
      user: true,
      assistant: true,
      tools: false,
      system: false,
    };
    currentIndex.value = 0;
    clearTimer();
    clearRemoteState();
  }

  function resetForSessionChange() {
    locateVersion += 1;
    clearActiveHighlight();
    currentIndex.value = 0;
    clearTimer();
    clearRemoteState();
  }

  function handleShortcut(event: KeyboardEvent) {
    if (
      !toValue(isActive) ||
      !currentSession.value ||
      !shouldHandleWebSessionConversationSearchShortcut(event)
    ) {
      return;
    }
    event.preventDefault();
    open();
  }

  const requestStateKey = computed(
    () =>
      `${Number(openState.value)}\0${currentSession.value?.id ?? ''}\0${normalizedQuery.value}\0${Number(filters.value.user)}${Number(filters.value.assistant)}${Number(filters.value.tools)}${Number(filters.value.system)}`
  );

  function requestIsCurrent(version: number, stateKey: string) {
    return version === requestVersion && stateKey === requestStateKey.value;
  }

  function isAbortLikeError(error: unknown) {
    return Boolean(
      error &&
        typeof error === 'object' &&
        'name' in error &&
        String((error as { name?: unknown }).name || '') === 'AbortError'
    );
  }

  async function ensureMatchLoaded(match: WebSessionConversationSearchMatch, version: number) {
    const session = currentSession.value;
    if (!session) {
      return;
    }
    while (
      version === locateVersion &&
      currentSession.value?.id === session.id &&
      !allBlocks.value.some(block => matchesWebSessionConversationSearchTarget(block, match))
    ) {
      if (!(await loadEarlierHistory(session.id))) {
        return;
      }
    }
  }

  async function locateMatch(match: WebSessionConversationSearchMatch) {
    const version = ++locateVersion;
    await ensureMatchLoaded(match, version);
    await nextTick();
    if (version !== locateVersion || !openState.value) return;
    const block = findFirstMatchingVisibleBlock(match);
    if (block) {
      scrollToBlock(block.key, refreshActiveHighlight() ?? undefined);
    }
  }

  function clearActiveHighlight() {
    activeHighlight?.removeAttribute('data-search-active');
    activeHighlight?.removeAttribute('aria-current');
    activeHighlight = null;
  }

  function refreshActiveHighlight() {
    const match = openState.value ? currentMatch.value : null;
    const block = match ? findFirstMatchingVisibleBlock(match) : null;
    const highlight =
      block && match
        ? (getBlockElement?.(block.key)?.querySelectorAll<HTMLElement>(
            '.markdown-search-highlight'
          )[match.occurrenceIndex ?? 0] ?? null)
        : null;
    if (activeHighlight !== highlight) clearActiveHighlight();
    activeHighlight = highlight;
    activeHighlight?.setAttribute('data-search-active', 'true');
    activeHighlight?.setAttribute('aria-current', 'true');
    return activeHighlight;
  }

  function getBlockQuery(block: WebSessionBlock) {
    return openState.value && isWebSessionConversationSearchKindEnabled(block.kind, filters.value)
      ? normalizedQuery.value
      : '';
  }

  function handleInputKeydown(event: KeyboardEvent) {
    if (event.isComposing) return;
    if (event.key === 'Enter') {
      event.preventDefault();
      void navigate(event.shiftKey ? 'previous' : 'next');
    } else if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      close();
    }
  }

  async function loadRemote() {
    const session = currentSession.value;
    const requestedQuery = normalizedQuery.value;
    const requestedFilters = { ...filters.value };
    if (
      !openState.value ||
      !session ||
      !requestedQuery ||
      !Object.values(requestedFilters).some(Boolean)
    ) {
      return;
    }

    invalidateRequest();
    const version = requestVersion;
    const stateKey = requestStateKey.value;
    const controller = new AbortController();
    abortController = controller;
    remoteMatches.value = [];
    remoteLoading.value = true;
    remoteError.value = false;
    let locateInitialRemoteMatch = matches.value.length === 0;

    try {
      let cursor = '';
      while (true) {
        const result = await webSessionApi.searchConversation(
          session.projectId,
          session.id,
          {
            query: requestedQuery,
            includeUser: requestedFilters.user,
            includeAssistant: requestedFilters.assistant,
            includeTools: requestedFilters.tools,
            includeSystem: requestedFilters.system,
            cursor: cursor || undefined,
            limit: 100,
          },
          { signal: controller.signal }
        );
        if (!requestIsCurrent(version, stateKey)) {
          return;
        }

        remoteMatches.value = [...remoteMatches.value, ...result.items];
        if (locateInitialRemoteMatch && matches.value.length > 0) {
          locateInitialRemoteMatch = false;
          await nextTick();
          const latestMatchIndex = matches.value.length - 1;
          const latestMatch = matches.value[latestMatchIndex];
          if (latestMatch) {
            currentIndex.value = latestMatchIndex;
            await locateMatch(latestMatch);
          }
        }
        if (result.done || !result.nextCursor) {
          break;
        }
        cursor = result.nextCursor;
      }
    } catch (error) {
      if (!requestIsCurrent(version, stateKey) || isAbortLikeError(error)) {
        return;
      }
      remoteError.value = true;
      console.error('[Web Session] Failed to search session conversation', error);
    } finally {
      if (abortController === controller) {
        abortController = null;
        remoteLoading.value = false;
      }
    }
  }

  function scheduleRemoteSearch() {
    clearTimer();
    if (
      !openState.value ||
      !normalizedQuery.value ||
      !currentSession.value ||
      !Object.values(filters.value).some(Boolean) ||
      typeof window === 'undefined'
    ) {
      return;
    }
    searchTimer = window.setTimeout(() => {
      searchTimer = null;
      void loadRemote();
    }, REMOTE_SEARCH_DELAY_MS);
  }

  async function navigate(direction: 'previous' | 'next') {
    if (matches.value.length === 0) {
      return;
    }
    const nextIndex =
      (currentIndex.value + (direction === 'previous' ? -1 : 1) + matches.value.length) %
      matches.value.length;
    currentIndex.value = nextIndex;
    const match = matches.value[nextIndex];
    if (match) {
      await locateMatch(match);
    }
  }

  function selectPage(page: number) {
    const nextIndex = Math.trunc(page) - 1;
    const match = matches.value[nextIndex];
    if (!match) {
      return;
    }
    currentIndex.value = nextIndex;
    void locateMatch(match);
  }

  function isBlockMatch(block: WebSessionBlock) {
    return visibleState.value.get(block.key)?.match === true;
  }

  function isBlockActive(block: WebSessionBlock) {
    return visibleState.value.get(block.key)?.active === true;
  }

  watch(
    [query, filters],
    () => {
      locateVersion += 1;
      clearActiveHighlight();
      currentIndex.value = 0;
      clearTimer();
      clearRemoteState();
      if (openState.value && normalizedQuery.value) {
        void nextTick().then(() => {
          if (!openState.value || !normalizedQuery.value) return;
          const latestMatchIndex = matches.value.length - 1;
          const latestMatch = matches.value[latestMatchIndex];
          if (latestMatch) {
            currentIndex.value = latestMatchIndex;
            void locateMatch(latestMatch);
          }
        });
        scheduleRemoteSearch();
      }
    },
    { deep: true }
  );

  watch(matches, (nextMatches, previousMatches) => {
    if (nextMatches.length === 0) {
      currentIndex.value = 0;
      return;
    }
    const previousMatch = previousMatches[currentIndex.value] ?? null;
    currentIndex.value = resolveWebSessionConversationSearchMatchIndex(
      nextMatches,
      previousMatch,
      currentIndex.value
    );
  });

  onMounted(() => window.addEventListener('keydown', handleShortcut));
  // Streaming updates and raw/Markdown toggles may replace the active mark.
  onUpdated(refreshActiveHighlight);
  onScopeDispose(() => {
    locateVersion += 1;
    clearActiveHighlight();
    window.removeEventListener('keydown', handleShortcut);
    clearTimer();
    invalidateRequest();
  });

  return {
    inputRef,
    openState,
    query,
    filters,
    currentIndex,
    matches,
    hasPrevious,
    hasNext,
    hasNonDefaultFilters,
    resultLabel,
    normalizedQuery,
    open,
    close,
    resetForSessionChange,
    scheduleRemoteSearch,
    navigate,
    selectPage,
    isBlockMatch,
    isBlockActive,
    getBlockQuery,
    handleInputKeydown,
  };
}
