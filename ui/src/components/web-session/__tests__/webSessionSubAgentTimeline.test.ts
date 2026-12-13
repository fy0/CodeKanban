// @vitest-environment happy-dom

import { mount, flushPromises } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import zhCN from '@/i18n/locales/zh-CN';
import type { WebSessionBlock, WebSessionSubAgent } from '@/stores/webSession';
import WebSessionSubAgentConversation from '../WebSessionSubAgentConversation.vue';
import WebSessionSubAgentMenu from '../WebSessionSubAgentMenu.vue';
import { projectWebSessionVisibleTimelineBlocks } from '../webSessionCompactTimeline';
import { resolveWebSessionTimelineSubAgent } from '../webSessionTimelineRole';
import {
  belongsToMainTimeline,
  mergeSubAgentHistory,
  subAgentCommandPreview,
} from '../webSessionSubAgentTimeline';

const { fetchHistoryWindow } = vi.hoisted(() => ({ fetchHistoryWindow: vi.fn() }));
vi.mock('@/stores/webSession', () => ({ useWebSessionStore: () => ({ fetchHistoryWindow }) }));

function agent(id: string): WebSessionSubAgent {
  return {
    id,
    title: id,
    nickname: '',
    role: '',
    path: '',
    summary: '',
    status: 'running',
    latestOrderIndex: 0,
  };
}

const agents = new Map(['picker', 'support', 'root'].map(id => [id, agent(id)]));

function command(orderIndex: number, sourceThreadId = 'picker'): WebSessionBlock {
  const key = 'item-' + orderIndex;
  return {
    key,
    id: key,
    orderIndex,
    sourceThreadId,
    kind: 'tool',
    itemType: 'tool',
    text: '',
    timestamp: orderIndex,
    attachments: [],
    tool: {
      id: key,
      kind: 'command_execution',
      name: 'Shell',
      status: 'done',
      input: { command: 'echo ' + orderIndex },
    },
  };
}

function mainTimeline(blocks: WebSessionBlock[]) {
  return projectWebSessionVisibleTimelineBlocks(
    blocks.filter(block =>
      belongsToMainTimeline(
        block,
        resolveWebSessionTimelineSubAgent(block.sourceThreadId, 'root', agents),
        true
      )
    ),
    'codex'
  );
}

function reply(index: number, text: string, thread = 'picker'): WebSessionBlock {
  return {
    ...command(index, thread),
    kind: 'assistant',
    itemType: 'agent_message',
    text,
    tool: undefined,
  };
}

describe('sub-agent conversations', () => {
  it('removes interleaved child rows and root lifecycle notices before grouping main commands', () => {
    const rows = mainTimeline([
      command(1, 'root'),
      command(2),
      command(3, 'support'),
      {
        ...reply(4, 'Agent /root received input', 'root'),
        kind: 'system',
        itemType: 'sub_agent_activity',
      },
      reply(5, 'Child result'),
      command(6, 'root'),
      reply(7, 'Main result', 'root'),
    ]);
    expect(rows).toHaveLength(2);
    expect(rows[0]!.payload?.commandGroupSourceIds).toEqual(['item-1', 'item-6']);
    expect(rows[1]!.text).toBe('Main result');
  });

  it('keeps unknown threads and failed root delegation calls accessible', () => {
    const call = command(2, 'root');
    call.tool!.kind = 'sub_agent_tool_call';
    const failure = command(3, 'root');
    failure.tool!.kind = 'collabAgentToolCall';
    failure.tool!.status = 'error';
    const unknown = reply(1, 'Unknown', 'unknown');
    expect(mainTimeline([unknown, call, failure])).toEqual([unknown, failure]);
    expect(belongsToMainTimeline(call, null, false)).toBe(true);
  });

  it('merges only the requested thread with live updates taking precedence', () => {
    const old = reply(2, 'Partial');
    const current = reply(2, 'Complete');
    const notice = { ...reply(3, 'Agent /root/picker activity'), itemType: 'sub_agent_activity' };
    expect(
      mergeSubAgentHistory(
        'picker',
        [old, command(1), reply(3, 'other', 'support')],
        [current, notice, command(5, 'root')]
      )
    ).toEqual([command(1), current]);
  });

  it('shows the delegated prompt only to its receiver and prefers the recorded user turn', () => {
    const call = command(1, 'root');
    call.tool!.kind = 'sub_agent_tool_call';
    call.tool!.input = { prompt: 'Check the pagination', receiverThreadIds: ['picker'] };
    const task = { ...reply(2, 'Check the pagination'), kind: 'user' as const };
    expect(mergeSubAgentHistory('picker', [], [call])).toMatchObject([
      { kind: 'user', text: task.text, sourceThreadId: 'picker' },
    ]);
    expect(mergeSubAgentHistory('support', [], [call])).toEqual([]);
    expect(mergeSubAgentHistory('picker', [task], [call])).toEqual([task]);
  });

  it('pages, filters and inspects tool records in a read-only child session', async () => {
    const tool = command(2);
    fetchHistoryWindow
      .mockResolvedValueOnce({ items: [tool], hasMore: true, beforeCursor: '2' })
      .mockResolvedValueOnce({ items: [reply(1, 'Earlier response')], hasMore: false });
    const wrapper = mount(WebSessionSubAgentConversation, {
      props: {
        sessionId: 'session',
        agent: agent('picker'),
        blocks: [reply(3, '**Current** response'), reply(4, 'Another agent', 'support')],
        showReasoning: true,
      },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zhCN } })],
      },
    });
    await flushPromises();
    expect(fetchHistoryWindow).toHaveBeenCalledWith(
      'session',
      expect.objectContaining({ sourceThreadId: 'picker' })
    );
    expect(wrapper.text()).not.toContain('Another agent');
    expect(wrapper.get('.chat-markdown strong').text()).toBe('Current');
    expect(wrapper.find('textarea').exists()).toBe(false);
    await wrapper.get('.agent-tool-row').trigger('click');
    expect(wrapper.emitted('openTool')?.[0]).toEqual([tool]);
    await wrapper.get('.page-controls button').trigger('click');
    await flushPromises();
    expect(fetchHistoryWindow).toHaveBeenLastCalledWith(
      'session',
      expect.objectContaining({ sourceThreadId: 'picker', beforeCursor: '2' })
    );
    expect(wrapper.get('article').text()).toContain('Earlier response');
    await wrapper.get('input').setValue('Earlier');
    expect(wrapper.findAll('article')).toHaveLength(1);
    expect(wrapper.text()).not.toContain('Current');
    wrapper.unmount();
  });

  it('keeps old agents accessible and isolates a late page when switching agents', async () => {
    const roster = Array.from({ length: 13 }, (_, i) => ({
      ...agent('child-' + i),
      status: 'completed' as const,
      latestOrderIndex: i,
    }));
    const active = agent('active');
    let resolvePage!: (value: unknown) => void;
    fetchHistoryWindow
      .mockReturnValueOnce(new Promise(resolve => (resolvePage = resolve)))
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ items: [reply(1, 'First result', 'child-0')], hasMore: false });
    const wrapper = mount(WebSessionSubAgentMenu, {
      props: {
        sessionId: 'session',
        agents: [...roster, active],
        activeAgents: [active],
        blocks: [],
        isActive: true,
        showReasoning: false,
      },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zhCN } })],
        stubs: {
          Popover: {
            props: ['show'],
            template:
              '<div><span @click="$emit(\'update:show\', !show)"><slot name="trigger" /></span><slot v-if="show" /></div>',
          },
          Drawer: { template: '<div><slot /></div>' },
          Dropdown: {
            template: '<button class="switch-agent" @click="$emit(\'select\', \'child-0\')" />',
          },
        },
      },
    });
    const trigger = wrapper.get('.composer-sub-agent-trigger');
    expect(trigger.text()).toBe('1/14');
    await trigger.trigger('click');
    const entries = wrapper.findAll('.agent-entry');
    expect(entries).toHaveLength(14);
    expect(entries[0]!.text()).toContain('active');
    expect(entries[13]!.text()).toContain('child-0');
    await entries[0]!.trigger('click');
    await wrapper.get('.switch-agent').trigger('click');
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(true);
    await wrapper.get('.page-controls button').trigger('click');
    await flushPromises();
    resolvePage({ items: [reply(2, 'Late result', 'active')], hasMore: true, beforeCursor: '2' });
    await flushPromises();
    expect(wrapper.get('.agent-history').text()).toContain('First result');
    expect(wrapper.text()).not.toContain('Late result');
    expect(wrapper.find('.page-controls').exists()).toBe(false);
    await wrapper.setProps({ isActive: false });
    expect(wrapper.find('.agent-drawer').exists()).toBe(false);
    wrapper.unmount();
  });
});

describe('sub-agent command previews', () => {
  it.each([
    [
      '"C:\\Program Files\\PowerShell\\7\\pwsh.exe" -Command \'Get-Content file.ts\'',
      'Get-Content file.ts',
    ],
    ['pwsh -NoLogo -NoProfile -c "echo 42"', 'echo 42'],
    ['"powershell.exe" -Command Get-ChildItem', 'Get-ChildItem'],
    ["/bin/bash -lc 'rg test src'", 'rg test src'],
    ['cmd.exe /c node --check index.js', 'node --check index.js'],
    [
      'pwsh -Command "[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); node --check index.js"',
      'node --check index.js',
    ],
    ['npm test -- --run', 'npm test -- --run'],
    ['pwsh -File tools.ps1', 'pwsh -File tools.ps1'],
    ['echo pwsh -Command hello', 'echo pwsh -Command hello'],
  ])('shortens only recognized launchers in %s', (input, expected) => {
    expect(subAgentCommandPreview(input)).toBe(expected);
  });
});
