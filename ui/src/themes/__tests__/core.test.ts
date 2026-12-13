import { describe, expect, it } from 'vitest';
import builtin from '../builtin.json';
import { CHAT_LAYOUT_PRESETS, matchesChatLayoutPreset } from '../chatLayoutPresets';
import { themeContractCases } from './contracts';

describe('appearance data contracts', () => {
  for (const test of themeContractCases(builtin)) it(test.name, test.run);
});

describe('chat layout presets', () => {
  it('matches each preset exactly including corner radius', () => {
    expect(matchesChatLayoutPreset(CHAT_LAYOUT_PRESETS.classic, 'classic')).toBe(true);
    expect(matchesChatLayoutPreset({ ...CHAT_LAYOUT_PRESETS.classic, radius: 12 }, 'classic')).toBe(
      false
    );
    expect(matchesChatLayoutPreset(CHAT_LAYOUT_PRESETS.hybrid, 'hybrid')).toBe(true);
    expect(matchesChatLayoutPreset(CHAT_LAYOUT_PRESETS.modern, 'modern')).toBe(true);
  });
});
