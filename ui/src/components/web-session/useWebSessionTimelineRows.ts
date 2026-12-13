import { computed, type Ref } from 'vue';

import type {
  WebSessionApprovalState,
  WebSessionBlock,
  WebSessionLiveState,
  WebSessionToolBlock,
  WebSessionUserInputState,
} from '@/stores/webSession';
import { normalizeWebSessionActivityToolKind } from '@/constants/webSessionActivityDisplayMode';
import { projectWebSessionVisibleTimelineBlocks } from './webSessionCompactTimeline';
import {
  hasWebSessionApprovalRow,
  isWebSessionPendingInteraction,
  prepareWebSessionInteractionRows,
  withWebSessionPendingInteraction,
} from './webSessionInteractionTimeline';

export function isReasoningBlock(block: WebSessionBlock) {
  const tool = block.tool;
  return (
    !!tool &&
    (normalizeWebSessionActivityToolKind(tool.kind) === 'reasoning' ||
      normalizeWebSessionActivityToolKind(String(tool.meta?.kind ?? '')) === 'reasoning')
  );
}

export function isActiveTimelineTool(tool: WebSessionToolBlock, live: WebSessionLiveState) {
  const active = live.tool;
  return Boolean(
    live.running &&
      tool.status === 'running' &&
      ((active?.groupId && tool.commandGroup?.id === active.groupId) ||
        (active?.id && tool.id === active.id))
  );
}

export function useWebSessionTimelineRows(options: {
  session: Readonly<Ref<{ id: string; agent: string } | null>>;
  liveBlocks: Readonly<Ref<WebSessionBlock[]>>;
  timelineBlocks: Readonly<Ref<WebSessionBlock[]>>;
  pendingApproval: Readonly<Ref<WebSessionApprovalState | null>>;
  pendingUserInput: Readonly<Ref<WebSessionUserInputState | null>>;
  showReasoning: Readonly<Ref<boolean>>;
  isHistoryWindow: () => boolean;
  belongsToMain: (block: WebSessionBlock) => boolean;
  shouldRender: (block: WebSessionBlock) => boolean;
}) {
  const { session, liveBlocks, timelineBlocks, pendingApproval, pendingUserInput } = options;
  function isPending(block: WebSessionBlock) {
    return (
      isWebSessionPendingInteraction(block, 'approval', pendingApproval.value) ||
      isWebSessionPendingInteraction(block, 'user_input', pendingUserInput.value)
    );
  }

  // Keep snapshot-only requests in order until the corresponding history rows arrive.
  const interactionFallbacks = computed<{ sessionId: string; rows: WebSessionBlock[] }>(
    previous => {
      const sessionId = session.value?.id ?? '';
      const retained = previous?.sessionId === sessionId ? previous.rows : [];
      if (!pendingApproval.value && !pendingUserInput.value && !retained.length) {
        return { sessionId, rows: [] };
      }
      const sourceRows = prepareWebSessionInteractionRows(liveBlocks.value);
      const sourceKeys = new Set(sourceRows.map(block => block.key));
      const missing = retained.filter(
        block => !sourceKeys.has(block.key) && !hasWebSessionApprovalRow(sourceRows, block)
      );
      const withApproval = withWebSessionPendingInteraction(
        [...sourceRows, ...missing],
        'approval',
        pendingApproval.value
      );
      const withInput = withWebSessionPendingInteraction(
        withApproval,
        'user_input',
        pendingUserInput.value
      );
      return { sessionId, rows: withInput.filter(block => !sourceKeys.has(block.key)) };
    }
  );

  const visibleBlocks = computed(() => {
    const agent = session.value?.agent;
    const filtered = timelineBlocks.value.filter(block => {
      if (!options.belongsToMain(block) && !isPending(block)) return false;
      if (isReasoningBlock(block)) {
        // A Pi turn can have reasoning and tools with no assistant message.
        return (agent === 'pi' || options.showReasoning.value) && !!block.tool?.output?.trim();
      }
      return options.shouldRender(block);
    });
    const rows = prepareWebSessionInteractionRows(filtered);
    if (!options.isHistoryWindow() && interactionFallbacks.value.rows.length) {
      const keys = new Set(rows.map(row => row.key));
      for (const fallback of interactionFallbacks.value.rows) {
        if (keys.has(fallback.key) || hasWebSessionApprovalRow(rows, fallback)) continue;
        const index = rows.findIndex(row => row.timestamp > fallback.timestamp);
        rows.splice(index < 0 ? rows.length : index, 0, fallback);
      }
    }
    return projectWebSessionVisibleTimelineBlocks(rows, agent);
  });
  const pendingTimelineInteraction = computed(() => visibleBlocks.value.find(isPending));
  return { visibleBlocks, pendingTimelineInteraction };
}
