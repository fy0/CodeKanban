import { describe, expect, it } from 'vitest';
import type {
  WebSessionAgyModelInfo,
  WebSessionCodexModelInfo,
  WebSessionDevinModelInfo,
  WebSessionPiModelInfo,
} from '@/types/models';
import {
  filterUnifiedModelPickerGroups,
  formatShortModelHeaderName,
  formatUnifiedEffortLabel,
  isSameUnifiedModelFamily,
  resolveUnifiedEffortForModel,
  resolveUnifiedModelIdFromOptionValue,
  resolveUnifiedSelectionForEffortClick,
  resolveUnifiedSupportedEfforts,
  shouldShowTriggerEffortLabel,
  type UnifiedModelPickerGroup,
  type UnifiedPickerEffortContext,
} from '../webSessionModelPicker';
import { codexModelSelectionValue } from '../webSessionCodexModelPicker';
import { duplicateDevinModelOptionValue } from '../webSessionModelOptions';

const CODEX_MODELS: WebSessionCodexModelInfo[] = [
  {
    model: 'gpt-6.1-sol',
    displayName: 'GPT-6.1 Sol',
    defaultReasoningEffort: 'xhigh',
    supportedReasoningEfforts: ['low', 'medium', 'high', 'xhigh', 'max'],
  },
];

const DEVIN_MODELS: WebSessionDevinModelInfo[] = [
  {
    model: 'swe-2-medium',
    displayName: 'SWE-2 Medium',
    family: 'SWE-2',
    defaultReasoningEffort: 'medium',
    supportedReasoningEfforts: ['medium'],
  },
  {
    model: 'swe-2-high',
    displayName: 'SWE-2 High',
    family: 'SWE-2',
    defaultReasoningEffort: 'high',
    supportedReasoningEfforts: ['high'],
  },
  {
    model: 'fusion-opus-high-haiku',
    displayName: 'Fusion',
    family: 'Fusion',
    defaultReasoningEffort: 'default',
    supportedReasoningEfforts: [],
  },
];

const PI_MODELS: WebSessionPiModelInfo[] = [
  {
    provider: 'openai',
    id: 'gpt-5.6-sol',
    name: 'GPT-5.6 Sol',
    reasoning: true,
    reasoningEfforts: ['low', 'medium', 'high'],
    input: ['text'],
    contextWindow: 400000,
    maxTokens: 64000,
  },
  {
    provider: 'openai',
    id: 'gpt-4o-mini',
    name: 'GPT-4o mini',
    reasoning: false,
    input: ['text'],
    contextWindow: 128000,
    maxTokens: 16384,
  },
];

const AGY_MODELS: WebSessionAgyModelInfo[] = [
  {
    model: 'gemini-4-neon',
    displayName: 'Gemini 4 Neon',
    defaultReasoningEffort: 'high',
    supportedReasoningEfforts: ['low', 'medium', 'high', 'xhigh'],
    effortAdjustable: true,
  },
  {
    model: 'gemini-pro-orchestrator-neon',
    displayName: 'Orchestrator (Neon)',
    defaultReasoningEffort: 'default',
    supportedReasoningEfforts: [],
    effortAdjustable: false,
  },
];

function makeCtx(agent: UnifiedPickerEffortContext['agent']): UnifiedPickerEffortContext {
  return {
    agent,
    codexModels: CODEX_MODELS,
    devinModels: DEVIN_MODELS,
    piModels: PI_MODELS,
    agyModels: AGY_MODELS,
    agyDefaultModel: 'gemini-4-neon',
    agyDefaultEffort: 'high',
  };
}

describe('webSessionModelPicker', () => {
  it('resolves concrete supported efforts without default across all agents', () => {
    expect(resolveUnifiedSupportedEfforts(makeCtx('codex'), 'gpt-6.1-sol')).toEqual([
      'low',
      'medium',
      'high',
      'xhigh',
      'max',
    ]);
    expect(resolveUnifiedSupportedEfforts(makeCtx('claude'), 'opus')).toEqual([
      'low',
      'medium',
      'high',
      'max',
    ]);
    expect(resolveUnifiedSupportedEfforts(makeCtx('devin'), 'swe-2-high')).toEqual([
      'medium',
      'high',
    ]);
    expect(resolveUnifiedSupportedEfforts(makeCtx('devin'), 'fusion-opus-high-haiku')).toEqual([]);
    expect(resolveUnifiedSupportedEfforts(makeCtx('pi'), 'openai/gpt-5.6-sol')).toEqual([
      'none',
      'low',
      'medium',
      'high',
    ]);
    expect(resolveUnifiedSupportedEfforts(makeCtx('pi'), 'openai/gpt-4o-mini')).toEqual([]);
    expect(resolveUnifiedSupportedEfforts(makeCtx('agy'), 'gemini-4-neon')).toEqual([
      'low',
      'medium',
      'high',
      'xhigh',
    ]);
    expect(
      resolveUnifiedSupportedEfforts(makeCtx('agy'), 'gemini-pro-orchestrator-neon')
    ).toEqual([]);
  });

  it('auto-selects concrete fallback efforts when current effort is default or unsupported', () => {
    expect(resolveUnifiedEffortForModel(makeCtx('codex'), 'gpt-6.1-sol', 'default')).toBe('xhigh');
    expect(resolveUnifiedEffortForModel(makeCtx('claude'), 'opus', 'default')).toBe('high');
    expect(resolveUnifiedEffortForModel(makeCtx('devin'), 'swe-2-high', 'default')).toBe('high');
    expect(resolveUnifiedEffortForModel(makeCtx('pi'), 'openai/gpt-5.6-sol', 'default')).toBe(
      'medium'
    );
    expect(resolveUnifiedEffortForModel(makeCtx('pi'), 'openai/gpt-4o-mini', 'high')).toBe(
      'default'
    );
    expect(resolveUnifiedEffortForModel(makeCtx('agy'), 'gemini-4-neon', 'default')).toBe('high');
  });

  it('maps Devin family effort clicks to the matching variant model id', () => {
    const ctx = makeCtx('devin');
    expect(isSameUnifiedModelFamily(ctx, 'swe-2-high', 'swe-2-medium')).toBe(true);
    expect(resolveUnifiedSelectionForEffortClick(ctx, 'swe-2-high', 'medium')).toEqual({
      model: 'swe-2-medium',
      reasoningEffort: 'medium',
    });
  });

  it('decodes codex recent combinations and devin duplicate values', () => {
    expect(
      resolveUnifiedModelIdFromOptionValue(
        'codex',
        codexModelSelectionValue('gpt-6.1-sol', 'high')
      )
    ).toEqual({
      modelId: 'gpt-6.1-sol',
      encodedEffort: 'high',
    });
    expect(
      resolveUnifiedModelIdFromOptionValue('devin', duplicateDevinModelOptionValue('swe-2-high'))
    ).toEqual({
      modelId: 'swe-2-high',
    });
  });

  it('formats short model headers, effort labels, and avoids duplicate trigger effort suffixes', () => {
    expect(formatShortModelHeaderName('agy', 'Gemini 4 Neon')).toBe('4 Neon');
    expect(formatShortModelHeaderName('codex', 'GPT-6.1 Sol')).toBe('6.1 Sol');
    expect(formatUnifiedEffortLabel('agy', 'xhigh')).toBe('Extra');
    expect(formatUnifiedEffortLabel('codex', 'xhigh')).toBe('Xhigh');
    expect(shouldShowTriggerEffortLabel('SWE-2 High', 'High')).toBe(false);
    expect(shouldShowTriggerEffortLabel('Gemini 4 Neon', 'High')).toBe(true);
    expect(shouldShowTriggerEffortLabel('6.1S', 'Xhigh')).toBe(true);
  });

  it('filters grouped picker items across model labels, accents, and group names', () => {
    const groups: UnifiedModelPickerGroup[] = [
      {
        key: 'recent',
        label: 'Recently Used',
        items: [
          {
            key: 'recent:1',
            value: 'gpt-6.1-sol',
            modelId: 'gpt-6.1-sol',
            label: 'GPT-6.1 Sol',
            accentLabel: 'High',
          },
        ],
      },
      {
        key: 'all',
        label: 'All Models',
        items: [
          {
            key: 'all:1',
            value: 'gpt-6-luna',
            modelId: 'gpt-6-luna',
            label: 'GPT-6 Luna',
          },
        ],
      },
    ];
    expect(filterUnifiedModelPickerGroups(groups, 'sol high').map(g => g.key)).toEqual(['recent']);
    expect(filterUnifiedModelPickerGroups(groups, 'luna').map(g => g.key)).toEqual(['all']);
    expect(filterUnifiedModelPickerGroups(groups, 'missing')).toEqual([]);
  });
});
