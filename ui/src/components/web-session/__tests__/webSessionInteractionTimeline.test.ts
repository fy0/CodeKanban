// @vitest-environment happy-dom

import { h } from 'vue';
import { mount } from '@vue/test-utils';
import { createI18n } from 'vue-i18n';
import { describe, expect, it } from 'vitest';
import zhCN from '@/i18n/locales/zh-CN';
import type { WebSessionBlock, WebSessionUserInputQuestion } from '@/stores/webSession';
import WebSessionInteractionCard from '../WebSessionInteractionCard.vue';
import WebSessionInteractionReceipt from '../WebSessionInteractionReceipt.vue';
import { resolveWebSessionConversationSearchText } from '../webSessionConversationSearch';
import {
  isWebSessionPendingInteraction,
  prepareWebSessionInteractionRows,
  projectWebSessionInteractionTimeline,
  withWebSessionPendingInteraction,
} from '../webSessionInteractionTimeline';

const questions: WebSessionUserInputQuestion[] = [
  {
    id: 'resource_scope',
    header: '资源范围',
    question: '导出哪些配置？',
    options: [
      { label: '模板', description: '仅导出模板' },
      { label: '系统设置', description: '包括外观设置' },
    ],
    multiSelect: true,
    isOther: false,
    isSecret: false,
  },
  {
    id: 'conflict_strategy',
    header: '冲突策略',
    question: '冲突时怎么处理？',
    options: [],
    multiSelect: false,
    isOther: true,
    isSecret: false,
  },
  {
    id: 'secret',
    header: '凭证',
    question: '输入凭证',
    options: [],
    multiSelect: false,
    isOther: true,
    isSecret: true,
  },
];

function block(
  id: string,
  orderIndex: number,
  extra: Partial<WebSessionBlock> = {}
): WebSessionBlock {
  return {
    key: id,
    id,
    orderIndex,
    timestamp: orderIndex * 1000,
    kind: 'system',
    itemType: 'note',
    text: id,
    attachments: [],
    ...extra,
  };
}

const request = block('request', 1, {
  itemType: 'user_input_request',
  detail: { type: 'user_input_request', questions },
  sourceItemId: 'item-1',
  runId: 'run-1',
});
const response = block('response', 3, {
  itemType: 'user_input_response',
  detail: {
    type: 'user_input_response',
    answers: [
      { id: 'secret', label: 'secret', values: ['hidden-answer'] },
      { id: 'conflict_strategy', label: 'conflict_strategy', values: ['先显示确认'] },
      { id: 'resource_scope', label: 'resource_scope', values: ['模板', '系统设置'] },
    ],
  },
  payload: { iid: 'item-1', ans: { secret: ['hidden-answer'] } },
  runId: 'run-1',
});

describe('interaction timeline receipts', () => {
  it('keeps the original row and renders a complete, masked, question-ordered receipt', async () => {
    const message = block('between', 2, { kind: 'assistant' });
    const [pending] = projectWebSessionInteractionTimeline([request, message]);
    const [receipt, next] = projectWebSessionInteractionTimeline([request, message, response]);
    expect(receipt?.key).toBe(pending?.key);
    expect(next).toBe(message);
    expect(receipt?.detail?.answers?.map(answer => answer.label)).toEqual([
      '资源范围',
      '冲突策略',
      '凭证',
    ]);
    expect(resolveWebSessionConversationSearchText(receipt!)).not.toContain('hidden-answer');
    const content = h(WebSessionInteractionReceipt, {
      questions,
      answers: receipt!.detail!.answers,
    });
    const wrapper = mount(WebSessionInteractionCard, {
      props: { title: '助手提问', status: '待处理', state: 'waiting' },
      slots: { default: () => content },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': zhCN } })],
      },
    });
    const originalElement = wrapper.element;
    await wrapper.setProps({ state: 'submitting', status: '正在提交' });
    expect(wrapper.attributes('aria-busy')).toBe('true');
    await wrapper.setProps({ state: 'waiting', status: '待处理', error: '网络中断' });
    expect(wrapper.get('[role="alert"]').text()).toBe('网络中断');
    await wrapper.setProps({ state: 'answered', status: '已提交答案', error: undefined });
    expect(wrapper.element).toBe(originalElement);
    expect(wrapper.findAll('h4').map(title => title.text())).toEqual([
      '资源范围',
      '冲突策略',
      '凭证',
    ]);
    expect(wrapper.text()).toContain('仅导出模板');
    expect(wrapper.text()).toContain('先显示确认');
    expect(wrapper.text()).not.toMatch(/hidden-answer|conflict_strategy|resource_scope/);
  });

  it('keeps an unmatched response until the older request is loaded', () => {
    expect(projectWebSessionInteractionTimeline([response])).toEqual([response]);
    expect(projectWebSessionInteractionTimeline([request, response])).toHaveLength(1);
  });

  it('preserves the snapshot card key when the canonical request hydrates', () => {
    const pending = {
      id: 'item-1',
      itemId: 'item-1',
      prompt: '填写问题',
      requestedAt: 1000,
      questions,
      stale: false,
    };
    const [snapshot] = withWebSessionPendingInteraction([], 'user_input', pending);
    const [canonical] = prepareWebSessionInteractionRows([request]);
    expect(snapshot?.key).toBe(canonical?.key);
    expect(withWebSessionPendingInteraction([canonical!], 'user_input', pending)).toEqual([
      canonical,
    ]);
    expect(isWebSessionPendingInteraction(canonical!, 'user_input', pending)).toBe(true);
  });

  it('keeps user-input cancellation distinct from submission and retains restart recovery', () => {
    const cancellation = {
      ...response,
      payload: { iid: 'item-1', act: 'cancel' },
      detail: { type: 'user_input_response' as const },
    };
    const aborted = block('abort', 4, { itemType: 'run_abort', runId: 'run-1' });
    const [cancelled] = projectWebSessionInteractionTimeline([request, cancellation, aborted]);
    expect(cancelled?.payload?.act).toBe('cancel');
    expect(cancelled?.detail?.answers).toBeUndefined();
    expect(projectWebSessionInteractionTimeline([request, aborted])[0]?.interactionEnded).toBe(
      true
    );
    expect(
      projectWebSessionInteractionTimeline([
        request,
        { ...aborted, payload: { reason: 'process_restart' } },
      ])[0]?.interactionEnded
    ).toBeUndefined();
  });

  it('does not guess which identical legacy permission request was answered', () => {
    const approval = { type: 'approval_request' as const, prompt: 'Allow tool?' };
    const first = block('approval-1', 1, { detail: approval });
    const second = block('approval-2', 2, { detail: approval });
    const decision = block('decision', 3, {
      detail: { type: 'approval_response', prompt: approval.prompt, action: 'reject' },
    });
    expect(projectWebSessionInteractionTimeline([first, second, decision])).toEqual([
      first,
      second,
      decision,
    ]);
  });
});
