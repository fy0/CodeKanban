import { normalizeSessionContextWindow } from '@/constants/webSessionDefaults';
import { describe, expect, it } from 'vitest';
import {
  contextWindowOptions,
  contextWindowPending,
  supportsSessionContextWindowSetting,
} from '../webSessionContextWindow';

describe('context window settings', () => {
  it('uses decimal token presets for codex and rounded auto-compact presets for agy', () => {
    expect(contextWindowOptions('Default').map(option => option.value)).toEqual([
      0, 512000, 768000, 1000000,
    ]);
    expect(contextWindowOptions('Default', 'agy').map(option => option.value)).toEqual([
      0, 200000, 300000, 500000, 750000, 1000000,
    ]);
    expect(supportsSessionContextWindowSetting('codex')).toBe(true);
    expect(supportsSessionContextWindowSetting('agy')).toBe(true);
    expect(supportsSessionContextWindowSetting('claude')).toBe(false);
  });

  it('keeps saved auto-compact settings scoped to the matching agent', () => {
    expect(normalizeSessionContextWindow('agy', 500000)).toBe(500000);
    expect(normalizeSessionContextWindow('codex', 500000)).toBe(0);
    expect(normalizeSessionContextWindow('agy', 512000)).toBe(0);
    expect(normalizeSessionContextWindow('claude', 1000000)).toBe(0);
  });

  it('compares run settings rather than the effective token window', () => {
    expect(contextWindowPending(512000, 512000)).toBe(false);
    expect(contextWindowPending(768000, 512000)).toBe(true);
    expect(contextWindowPending(0, 512000)).toBe(true);
    expect(contextWindowPending(0, null)).toBe(false);
    expect(contextWindowPending(1000000, null)).toBe(true);
  });
});
