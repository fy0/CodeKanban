import type { SessionConversationSearchMatch } from '@/api/webSession';
import type { WebSessionBlock } from '@/stores/webSession';
import { stripMagicContextTags } from '@/utils/magicContextTags';
import { renderMarkdown } from '@/utils/markdown';

export type WebSessionConversationSearchFilters = {
  user: boolean;
  assistant: boolean;
  tools: boolean;
  system: boolean;
};

export type WebSessionConversationSearchMatch = {
  key?: string;
  id: string;
  sourceThreadId?: string;
  sourceTurnId?: string;
  sourceItemId?: string;
  orderIndex: number;
  kind: 'user' | 'assistant' | 'tool' | 'system' | string;
  toolId?: string;
  commandGroupId?: string;
  occurrenceIndex?: number;
};

const OPEN_CONVERSATION_SEARCH_BLOCKING_LAYER_SELECTOR =
  '[aria-modal="true"]:not([aria-hidden="true"]), [role="dialog"]:not([aria-hidden="true"])';
const CONVERSATION_SEARCH_BLOCKING_FOCUS_SELECTOR =
  '[aria-modal="true"], [role="dialog"], [role="menu"], [role="listbox"], [role="tooltip"]';

export function shouldHandleWebSessionConversationSearchShortcut(
  event: KeyboardEvent,
  ownerDocument: Document | null = typeof document !== 'undefined' ? document : null
) {
  if (
    event.defaultPrevented ||
    event.isComposing ||
    event.altKey ||
    !(event.ctrlKey || event.metaKey) ||
    event.key.toLowerCase() !== 'f'
  ) {
    return false;
  }
  if (ownerDocument?.querySelector(OPEN_CONVERSATION_SEARCH_BLOCKING_LAYER_SELECTOR)) {
    return false;
  }

  const eventPath =
    typeof event.composedPath === 'function' ? event.composedPath() : [event.target];
  if (eventPath.some(isConversationSearchBlockingFocusTarget)) {
    return false;
  }
  return !isConversationSearchBlockingFocusTarget(ownerDocument?.activeElement ?? null);
}

export function normalizeWebSessionConversationSearchQuery(value: unknown) {
  return String(value ?? '')
    .trim()
    .toLowerCase();
}

export function isWebSessionConversationSearchKindEnabled(
  kind: WebSessionBlock['kind'],
  filters: WebSessionConversationSearchFilters
) {
  if (kind === 'user') {
    return filters.user;
  }
  if (kind === 'assistant') {
    return filters.assistant;
  }
  if (kind === 'tool') {
    return filters.tools;
  }
  return filters.system;
}

export function resolveWebSessionConversationSearchText(block: WebSessionBlock) {
  const values: string[] = [block.text];
  if (block.kind === 'tool' && block.tool) {
    values.push(block.itemType);
    values.push(block.tool.name, block.tool.kind ?? '', block.tool.output ?? '');
    values.push(stringifySearchValue(block.tool.input));
    values.push(stringifySearchValue(block.tool.meta));
    values.push(stringifySearchValue(block.payload?.groupItems));
  } else if (block.kind === 'system') {
    values.push(
      block.itemType,
      block.detail?.type ?? '',
      block.detail?.prompt ?? '',
      block.detail?.approvalKind ?? '',
      block.detail?.command ?? '',
      stringifySearchValue(block.detail?.questions),
      stringifySearchValue(
        block.detail?.answers?.map(answer => (answer.masked ? { ...answer, values: [] } : answer))
      ),
      stringifySearchValue(block.detail?.type === 'user_input_response' ? undefined : block.payload)
    );
  }
  return values.filter(Boolean).join('\n').toLowerCase();
}

export function matchesWebSessionConversationSearch(
  block: WebSessionBlock,
  normalizedQuery: string,
  filters: WebSessionConversationSearchFilters
) {
  if (!normalizedQuery || !isWebSessionConversationSearchKindEnabled(block.kind, filters)) {
    return false;
  }
  return resolveWebSessionConversationSearchText(block).includes(normalizedQuery);
}

export function findWebSessionConversationSearchMatches(
  blocks: WebSessionBlock[],
  query: unknown,
  filters: WebSessionConversationSearchFilters,
  countOccurrences = countWebSessionConversationSearchOccurrences
): WebSessionConversationSearchMatch[] {
  const normalizedQuery = normalizeWebSessionConversationSearchQuery(query);
  if (!normalizedQuery) {
    return [];
  }
  return blocks
    .filter(block => isWebSessionConversationSearchKindEnabled(block.kind, filters))
    .flatMap(block =>
      Array.from({ length: countOccurrences(block, normalizedQuery) }, (_, occurrenceIndex) => ({
        key: block.key,
        id: block.id,
        sourceThreadId: block.sourceThreadId ?? undefined,
        sourceTurnId: block.sourceTurnId ?? undefined,
        sourceItemId: block.sourceItemId ?? undefined,
        orderIndex: block.orderIndex,
        kind: block.kind,
        toolId: block.tool?.id,
        commandGroupId: block.tool?.commandGroup?.id,
        occurrenceIndex,
      }))
    );
}

function escapeConversationSearchHtml(value: string) {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

const MARKDOWN_PUNCTUATION_ESCAPE_PATTERN = /\\([\\`*_{}[\]()#+\-.!~|>])/g;
const HTML_ENTITY_PATTERN = /&(?:#\d+|#x[0-9a-f]+|[a-z]+);/i;

export function textMightContainConversationSearchQuery(text: string, query: string) {
  const normalizedQuery = normalizeWebSessionConversationSearchQuery(query);
  if (!normalizedQuery || !text) {
    return false;
  }
  const lowered = stripMagicContextTags(text).toLowerCase();
  if (lowered.includes(normalizedQuery)) {
    return true;
  }
  if (
    lowered.includes('\\') &&
    lowered.replace(MARKDOWN_PUNCTUATION_ESCAPE_PATTERN, '$1').includes(normalizedQuery)
  ) {
    return true;
  }
  if (/[&<>"']/.test(normalizedQuery)) {
    if (lowered.includes(escapeConversationSearchHtml(normalizedQuery))) {
      return true;
    }
  }
  if (lowered.includes('&') && HTML_ENTITY_PATTERN.test(lowered)) {
    return true;
  }
  return false;
}

export function countWebSessionConversationSearchHighlights(html: string) {
  return html.split('<mark class="markdown-search-highlight">').length - 1;
}

export function countWebSessionConversationSearchOccurrences(
  block: WebSessionBlock,
  query: string
) {
  if (!query) return 0;
  if (block.kind === 'user' || block.kind === 'assistant') {
    if (!textMightContainConversationSearchQuery(block.text, query)) {
      return 0;
    }
    return countWebSessionConversationSearchHighlights(
      renderMarkdown(block.text, { textHighlightQuery: query, repairMalformedOuterFence: true })
    );
  }
  // Tool metadata can live behind a disclosure; keep a card-level fallback.
  return resolveWebSessionConversationSearchText(block).includes(query.toLowerCase()) ? 1 : 0;
}

function hasThreadCompatibleKey(
  index: Map<string, Set<string>>,
  key: string | undefined,
  threadId: string
) {
  if (!key) {
    return false;
  }
  const threads = index.get(key);
  if (!threads) {
    return false;
  }
  return !threadId || threads.has('') || threads.has(threadId);
}

function recordThreadKey(
  index: Map<string, Set<string>>,
  key: string | undefined,
  threadId: string
) {
  if (!key) {
    return;
  }
  let threads = index.get(key);
  if (!threads) {
    threads = new Set<string>();
    index.set(key, threads);
  }
  threads.add(threadId);
}

export function mergeWebSessionConversationSearchMatches(
  localMatches: WebSessionConversationSearchMatch[],
  remoteMatches: SessionConversationSearchMatch[],
  query = ''
): WebSessionConversationSearchMatch[] {
  const merged = [...localMatches];
  const seenIds = new Map<string, Set<string>>();
  const seenToolIds = new Map<string, Set<string>>();
  const seenCommandGroupIds = new Map<string, Set<string>>();
  const recordMatch = (match: WebSessionConversationSearchMatch) => {
    const threadId = match.sourceThreadId ?? '';
    recordThreadKey(seenIds, match.id, threadId);
    recordThreadKey(seenToolIds, match.toolId, threadId);
    recordThreadKey(seenCommandGroupIds, match.commandGroupId, threadId);
  };
  for (const existing of merged) {
    recordMatch(existing);
  }

  for (const match of remoteMatches) {
    const threadId = match.sourceThreadId ?? '';
    // Loaded content owns all its occurrences. A remote card must never collapse
    // those occurrences back into a single result or replace its visible key.
    if (
      hasThreadCompatibleKey(seenIds, match.id, threadId) ||
      hasThreadCompatibleKey(seenToolIds, match.toolId, threadId) ||
      hasThreadCompatibleKey(seenCommandGroupIds, match.commandGroupId, threadId)
    ) {
      continue;
    }
    const count =
      query && typeof match.text === 'string'
        ? textMightContainConversationSearchQuery(match.text, query)
          ? countWebSessionConversationSearchHighlights(
              renderMarkdown(match.text, {
                textHighlightQuery: query,
                repairMalformedOuterFence: true,
              })
            )
          : 0
        : 1;
    if (count > 0) {
      recordMatch(match);
    }
    for (let occurrenceIndex = 0; occurrenceIndex < count; occurrenceIndex += 1) {
      merged.push({ ...match, occurrenceIndex });
    }
  }
  return merged.sort((left, right) => {
    if (left.orderIndex !== right.orderIndex) {
      return left.orderIndex - right.orderIndex;
    }
    return (
      left.id.localeCompare(right.id) || (left.occurrenceIndex ?? 0) - (right.occurrenceIndex ?? 0)
    );
  });
}

export function areWebSessionConversationSearchMatchesEquivalent(
  left: WebSessionConversationSearchMatch,
  right: WebSessionConversationSearchMatch
) {
  return (
    (left.occurrenceIndex ?? 0) === (right.occurrenceIndex ?? 0) &&
    areWebSessionConversationSearchBlocksEquivalent(left, right)
  );
}

export function areWebSessionConversationSearchBlocksEquivalent(
  left: WebSessionConversationSearchMatch,
  right: WebSessionConversationSearchMatch
) {
  if (left.sourceThreadId && right.sourceThreadId && left.sourceThreadId !== right.sourceThreadId) {
    return false;
  }
  if (left.id && right.id && left.id === right.id) {
    return true;
  }
  if (left.toolId && right.toolId && left.toolId === right.toolId) {
    return true;
  }
  return Boolean(
    left.commandGroupId && right.commandGroupId && left.commandGroupId === right.commandGroupId
  );
}

export function resolveWebSessionConversationSearchMatchIndex(
  matches: WebSessionConversationSearchMatch[],
  activeMatch: WebSessionConversationSearchMatch | null | undefined,
  fallbackIndex: number
) {
  if (matches.length === 0) {
    return 0;
  }
  if (activeMatch) {
    const activeIndex = matches.findIndex(match =>
      areWebSessionConversationSearchMatchesEquivalent(match, activeMatch)
    );
    if (activeIndex >= 0) {
      return activeIndex;
    }
  }
  return Math.max(0, Math.min(Math.trunc(fallbackIndex), matches.length - 1));
}

export function matchesWebSessionConversationSearchTarget(
  block: WebSessionBlock,
  match: WebSessionConversationSearchMatch
) {
  if (
    block.sourceThreadId &&
    match.sourceThreadId &&
    block.sourceThreadId !== match.sourceThreadId
  ) {
    return false;
  }
  if (match.id && (block.id === match.id || block.interactionResponse?.id === match.id)) {
    return true;
  }
  if (match.toolId && block.tool?.id === match.toolId) {
    return true;
  }
  if (match.commandGroupId && block.tool?.commandGroup?.id === match.commandGroupId) {
    return true;
  }
  if (match.toolId && hasGroupedTool(block, match.toolId)) {
    return true;
  }
  return block.orderIndex === match.orderIndex && block.kind === match.kind;
}

function hasGroupedTool(block: WebSessionBlock, toolId: string) {
  const groupItems = block.payload?.groupItems;
  if (!Array.isArray(groupItems)) {
    return false;
  }
  return groupItems.some(item => {
    if (!item || typeof item !== 'object') {
      return false;
    }
    return String((item as { toolId?: unknown }).toolId ?? '').trim() === toolId;
  });
}

function stringifySearchValue(value: unknown) {
  if (value == null) {
    return '';
  }
  if (typeof value === 'string') {
    return value;
  }
  try {
    return JSON.stringify(value) ?? '';
  } catch {
    return String(value);
  }
}

function isConversationSearchBlockingFocusTarget(target: EventTarget | null) {
  return (
    target instanceof Element &&
    Boolean(target.closest(CONVERSATION_SEARCH_BLOCKING_FOCUS_SELECTOR))
  );
}
