import { ref } from 'vue';
import { describe, expect, it } from 'vitest';

import type {
  WebSessionApprovalState,
  WebSessionBlock,
  WebSessionUserInputState,
} from '@/stores/webSession';
import { isActiveTimelineTool, useWebSessionTimelineRows } from '../useWebSessionTimelineRows';

function row(id: string, changes: Partial<WebSessionBlock> = {}): WebSessionBlock {
  return {
    id,
    key: id,
    orderIndex: 1,
    kind: 'system',
    itemType: 'note',
    text: '',
    timestamp: 1000,
    attachments: [],
    ...changes,
  };
}

function approval(itemId: string): WebSessionApprovalState {
  return {
    id: itemId,
    itemId,
    kind: 'command',
    actionable: true,
    stale: false,
    requestedAt: 1000,
    command: 'echo hello',
    prompt: 'Allow command?',
  };
}

function timeline(initial: WebSessionBlock[]) {
  const session = ref({ id: 'session-1', agent: 'codex' });
  const blocks = ref(initial);
  const showReasoning = ref(false);
  const pendingApproval = ref<WebSessionApprovalState | null>(null);
  const pendingUserInput = ref<WebSessionUserInputState | null>(null);
  const { visibleBlocks, pendingTimelineInteraction } = useWebSessionTimelineRows({
    session,
    liveBlocks: blocks,
    timelineBlocks: blocks,
    pendingApproval,
    pendingUserInput,
    belongsToMain: block => block.sourceThreadId !== 'child',
    showReasoning,
    isHistoryWindow: () => false,
    shouldRender: () => true,
  });
  return {
    session,
    blocks,
    pendingApproval,
    pendingUserInput,
    pendingTimelineInteraction,
    showReasoning,
    ids: () => visibleBlocks.value.map(block => block.id),
  };
}

describe('timeline rows available to conversation search', () => {
  it('replaces a seconds-precision approval snapshot with its history row', () => {
    const view = timeline([]);
    view.pendingApproval.value = approval('call-1');
    expect(view.ids()).toEqual(['call-1']);
    const history = row('history-1', {
      sourceItemId: 'call-1',
      timestamp: 1220,
      detail: { type: 'approval_request', command: 'echo hello', prompt: 'Allow command?' },
    });
    view.blocks.value = [
      row('earlier', { timestamp: 900 }),
      row('other', { sourceItemId: 'call-2', timestamp: 1220, detail: history.detail }),
    ];
    expect(view.ids()).toEqual(['earlier', 'call-1', 'other']);
    view.blocks.value = [history];
    expect(view.ids()).toEqual(['history-1']);
    expect(view.pendingTimelineInteraction.value?.id).toBe('history-1');
    view.pendingApproval.value = null;
    expect(view.ids()).toEqual(['history-1']);
    expect(view.pendingTimelineInteraction.value).toBeUndefined();
  });

  it('keeps a missing request after resolution until its history arrives or the session changes', () => {
    const view = timeline([row('first')]);
    view.pendingApproval.value = approval('pending');
    expect(view.ids()).toEqual(['first', 'pending']);
    view.pendingApproval.value = null;
    expect(view.ids()).toEqual(['first', 'pending']);
    view.session.value = { id: 'session-2', agent: 'codex' };
    expect(view.ids()).toEqual(['first']);
  });

  it.each(['approval', 'user_input'] as const)(
    'keeps a child %s visible only while pending',
    kind => {
      const view = timeline([
        row('child-request', {
          sourceThreadId: 'child',
          detail: { type: kind === 'approval' ? 'approval_request' : 'user_input_request' },
        }),
      ]);
      const pending = approval('child-request');
      if (kind === 'approval') view.pendingApproval.value = pending;
      else view.pendingUserInput.value = { ...pending, questions: [] };
      expect(view.ids()).toEqual(['child-request']);
      view.pendingApproval.value = null;
      view.pendingUserInput.value = null;
      expect(view.ids()).toEqual([]);
    }
  );

  it.each([undefined, 'question-1'])(
    'matches a pending question once with source ID %s',
    sourceItemId => {
      const view = timeline([
        row('row-1', { sourceItemId, detail: { type: 'user_input_request' } }),
        row('other', { detail: { type: 'user_input_request' } }),
        row('async', {
          kind: 'assistant',
          text: 'question',
          detail: { type: 'async_user_input_request' },
        }),
      ]);
      view.pendingUserInput.value = { ...approval(sourceItemId ?? 'row-1'), questions: [] };
      expect(view.ids()).toEqual(['row-1', 'other', 'async']);
      expect(view.pendingTimelineInteraction.value?.id).toBe('row-1');
      view.pendingUserInput.value = null;
      expect(view.ids()).toEqual(['row-1', 'other', 'async']);
    }
  );

  it('shows non-empty Pi reasoning and folds adjacent tools even with reasoning disabled', () => {
    const tool = (name: string, kind: string, output: string) =>
      row(name, { kind: 'tool', tool: { id: name, name, kind, output, status: 'done' } });
    const view = timeline([
      tool('empty', 'reasoning', '  '),
      tool('thought', 'reasoning', 'Inspect files'),
      tool('read', 'dynamic_tool_call', 'read'),
      tool('list', 'dynamic_tool_call', 'list'),
    ]);
    expect(view.ids()).toEqual(['read', 'list']);
    view.session.value.agent = 'pi';
    expect(view.ids()).toHaveLength(2);
    expect(view.ids()[0]).toBe('thought');
    view.session.value.agent = 'codex';
    view.showReasoning.value = true;
    expect(view.ids()).toEqual(['thought', 'read', 'list']);
  });

  it('distinguishes an active group from an unrelated or completed cached tool', () => {
    const tool = { id: 'old', name: 'shell', status: 'running' as const };
    const live = {
      running: true,
      phase: 'tool' as const,
      updatedAt: 1,
      tool: { id: 'new', name: 'shell', groupId: 'commands' },
    };
    const grouped = { ...tool, commandGroup: { id: 'commands', count: 2 } };
    expect(isActiveTimelineTool(grouped, live)).toBe(true);
    expect(isActiveTimelineTool(tool, live)).toBe(false);
    expect(isActiveTimelineTool({ ...tool, id: 'new' }, live)).toBe(true);
    expect(isActiveTimelineTool({ ...grouped, status: 'done' }, live)).toBe(false);
  });
});
