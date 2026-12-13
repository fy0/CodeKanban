import { describe, expect, it } from 'vitest';
import type { WebSessionAgyModelInfo } from '@/types/models';
import {
  formatAgyShortModelName,
  resolveAgyDefaultSelection,
  resolveAgyEffortForModel,
  resolveAgySupportedEfforts,
} from '../webSessionAgyModelPicker';

const SAMPLE_MODELS: WebSessionAgyModelInfo[] = [
  {
    model: 'gemini-4-neon',
    displayName: 'Gemini 4 Neon',
    defaultReasoningEffort: 'high',
    supportedReasoningEfforts: ['low', 'medium', 'high', 'xhigh'],
    effortAdjustable: true,
  },
  {
    model: 'gemini-4-carbon',
    displayName: 'Gemini 4 Carbon',
    defaultReasoningEffort: 'medium',
    supportedReasoningEfforts: ['low', 'medium', 'high'],
    effortAdjustable: true,
  },
  {
    model: 'gemini-pro-orchestrator-neon',
    displayName: 'Orchestrator (Neon)',
    defaultReasoningEffort: 'default',
    supportedReasoningEfforts: [],
    effortAdjustable: false,
  },
  {
    model: 'claude-opus-5-5',
    displayName: 'Claude Opus 5.5',
    defaultReasoningEffort: 'medium',
    supportedReasoningEfforts: ['low', 'medium', 'high'],
    effortAdjustable: true,
  },
];

describe('webSessionAgyModelPicker', () => {
  it('auto-selects runtime default model and thinking level when settings are default', () => {
    expect(
      resolveAgyDefaultSelection({
        models: SAMPLE_MODELS,
        runtimeDefaultModel: 'gemini-4-neon',
        runtimeDefaultEffort: 'high',
        configuredModel: 'default',
        configuredEffort: 'default',
      })
    ).toEqual({
      model: 'gemini-4-neon',
      reasoningEffort: 'high',
    });
  });

  it('honors configured settings overrides when present', () => {
    expect(
      resolveAgyDefaultSelection({
        models: SAMPLE_MODELS,
        runtimeDefaultModel: 'gemini-4-neon',
        runtimeDefaultEffort: 'high',
        configuredModel: 'gemini-4-carbon',
        configuredEffort: 'low',
      })
    ).toEqual({
      model: 'gemini-4-carbon',
      reasoningEffort: 'low',
    });
  });

  it('falls back to the first catalog model if runtimeDefaultModel is absent', () => {
    expect(
      resolveAgyDefaultSelection({
        models: SAMPLE_MODELS,
      })
    ).toEqual({
      model: 'gemini-4-neon',
      reasoningEffort: 'high',
    });
  });

  it('returns no supported efforts for fixed models and concrete efforts for adjustable models', () => {
    expect(resolveAgySupportedEfforts(SAMPLE_MODELS, 'gemini-pro-orchestrator-neon')).toEqual([]);
    expect(resolveAgySupportedEfforts(SAMPLE_MODELS, 'gemini-4-neon')).toEqual([
      'low',
      'medium',
      'high',
      'xhigh',
    ]);
  });

  it('falls back to model default when switching to a model that does not support the current effort', () => {
    expect(
      resolveAgyEffortForModel(SAMPLE_MODELS, 'gemini-4-carbon', 'xhigh', 'gemini-4-neon', 'high')
    ).toBe('medium');
    expect(
      resolveAgyEffortForModel(
        SAMPLE_MODELS,
        'gemini-pro-orchestrator-neon',
        'high',
        'gemini-4-neon',
        'high'
      )
    ).toBe('default');
    expect(
      resolveAgyEffortForModel(SAMPLE_MODELS, 'gemini-4-neon', 'default', 'gemini-4-neon', 'high')
    ).toBe('high');
  });

  it('formats short model names', () => {
    expect(formatAgyShortModelName('Gemini 4 Neon')).toBe('4 Neon');
    expect(formatAgyShortModelName('Claude Opus 5.5')).toBe('Opus 5.5');
    expect(formatAgyShortModelName('Orchestrator (Neon)')).toBe('Orchestrator (Neon)');
  });

  it('retains an explicit effort while the catalog is loading', () => {
    expect(resolveAgyDefaultSelection({ models: [], configuredEffort: 'low' })).toEqual({
      model: '',
      reasoningEffort: 'low',
    });
  });
});
