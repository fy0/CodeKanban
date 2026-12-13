import { describe, expect, it } from 'vitest';

import { TERMINAL_THEME_PRESETS } from '@/constants/terminalThemes';
import { THEME_PRESETS, getPresetById } from '@/constants/themes';
import type { ThemeSettings } from '@/stores/settings';
import { toLegacyTheme } from '@/themes/adapter';
import builtinThemes from '@/themes/builtin.json';
import { resolveTheme, validateManifest } from '@/themes/core';
import { getContrastRatio } from '@/utils/color';
import { createThemeOverrides } from '@/utils/themeOverrides';
import { createThemeSemanticPalette } from '@/utils/themeSemanticPalette';

function presetTheme(id: string): ThemeSettings {
  const theme = getPresetById(id)?.colors;
  if (!theme) {
    throw new Error(`Missing theme preset: ${id}`);
  }
  return theme;
}

describe('createThemeSemanticPalette', () => {
  it('keeps the v0.44.1 light workflow and status colors', () => {
    const palette = createThemeSemanticPalette(presetTheme('light'), '#333333');

    expect(palette.colorScheme).toBe('light');
    expect(palette.plan).toBe('#6366f1');
    expect(palette.link).toBe('#255a8f');
    expect(palette.linkHover).toBe('#1f4c7f');
    expect(palette.working).toBe('#8b5cf6');
    expect(palette.completion).toBe('#10b981');
    expect(palette.approval).toBe('#f79009');
    expect(palette.planApproval).toBe('#0891b2');
    expect(palette.redirect).toBe('#2563eb');
    expect(palette.queue).toBe('#4f46e5');
    expect(palette.success).toBe('#52c41a');
    expect(palette.warning).toBe('#fa8c16');
    expect(palette.error).toBe('#f5222d');
    expect(palette.projectTerminal).toBe('#18a058');
    expect(palette.projectTerminalSoft).toBe('#eaf8e3');
    expect(palette.projectWebSession).toBe('#2080f0');
    expect(palette.projectWebSessionSoft).toBe('#e7edf5');
    expect(palette.sidebarFooter).toBe('#FFFFFF');
    expect(palette.changeAddition).toBe('#15803d');
    expect(palette.changeDeletion).toBe('#dc2626');
    expect(palette.changeWarning).toBe('#b45309');
    expect(palette.shadowSubtle).toBe('rgba(15, 23, 42, 0.06)');
    expect(palette.workspaceBackground).toBe(
      'linear-gradient(180deg, rgba(246, 241, 232, 0.78), rgba(255, 255, 255, 0.94))'
    );
  });

  it('preserves the high-contrast dark status colors', () => {
    const palette = createThemeSemanticPalette(presetTheme('dark'), '#D4D4D4');

    expect(palette.colorScheme).toBe('dark');
    expect(palette.success).toBe('#89d185');
    expect(palette.warning).toBe('#cca700');
    expect(palette.error).toBe('#f48771');
    expect(palette.info).toBe('#75beff');
    expect(palette.planApproval).toBe('#4ec9b0');
    expect(palette.projectTerminal).toBe('#89d185');
    expect(palette.projectWebSession).toBe('#75beff');
    expect(palette.sidebarFooter).not.toBe(palette.surface);
  });

  it('applies independent custom workflow and workspace roles', () => {
    const palette = createThemeSemanticPalette(
      {
        ...presetTheme('light'),
        workingColor: '#111111',
        completionColor: '#222222',
        approvalColor: '#333333',
        changeAdditionColor: '#444444',
        workspaceTopColor: '#555555',
        workspaceBottomColor: '#666666',
      },
      '#333333'
    );

    expect(palette.working).toBe('#111111');
    expect(palette.completion).toBe('#222222');
    expect(palette.approval).toBe('#333333');
    expect(palette.changeAddition).toBe('#444444');
    expect(palette.workspaceBackground).toBe(
      'linear-gradient(180deg, rgba(85, 85, 85, 0.78), rgba(102, 102, 102, 0.94))'
    );
  });

  it('guarantees readable text, borders, links and buttons across all theme presets', () => {
    for (const preset of THEME_PRESETS) {
      const resolvedText = preset.colors.textColor || (preset.isDark ? '#D9D9D9' : '#333333');
      const palette = createThemeSemanticPalette(preset.colors, resolvedText);
      const overrides = createThemeOverrides(
        preset.colors,
        resolvedText,
        palette.controlBorder,
        palette.controlBorderHover
      );

      expect(palette.colorScheme, preset.id).toBe(preset.isDark ? 'dark' : 'light');
      expect(preset.colors.borderColor, preset.id).toBeTruthy();
      expect(
        getContrastRatio(palette.textPrimary, palette.surface),
        preset.id
      ).toBeGreaterThanOrEqual(4.5);
      expect(
        getContrastRatio(palette.textPrimary, palette.canvas),
        preset.id
      ).toBeGreaterThanOrEqual(4.5);
      expect(
        getContrastRatio(palette.accentContrast, palette.accent),
        preset.id
      ).toBeGreaterThanOrEqual(4.5);
      expect(
        getContrastRatio(palette.warningContrast, palette.warning),
        preset.id
      ).toBeGreaterThanOrEqual(4.5);
      expect(getContrastRatio(palette.border, palette.surface), preset.id).toBeGreaterThanOrEqual(
        1.15
      );
      expect(
        getContrastRatio(palette.controlBorder, palette.surface),
        preset.id
      ).toBeGreaterThanOrEqual(1.25);

      if (preset.id !== 'light' && preset.id !== 'dark') {
        expect(
          getContrastRatio(palette.textSecondary, palette.surface),
          preset.id
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(palette.textMuted, palette.surface),
          preset.id
        ).toBeGreaterThanOrEqual(3.0);
        expect(getContrastRatio(palette.link, palette.surface), preset.id).toBeGreaterThanOrEqual(
          4.5
        );
        expect(getContrastRatio(palette.accent, palette.surface), preset.id).toBeGreaterThanOrEqual(
          3.0
        );

        for (const key of ['success', 'warning', 'error', 'info'] as const) {
          expect(
            getContrastRatio(palette[key], palette.surface),
            `${preset.id}.${key}`
          ).toBeGreaterThanOrEqual(4.0);
        }

        const btn = overrides.Button!;
        expect(
          getContrastRatio(btn.textColorInfo!, palette.info),
          `${preset.id}.btn.info`
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorSuccess!, palette.success),
          `${preset.id}.btn.success`
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorWarning!, palette.warning),
          `${preset.id}.btn.warning`
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorError!, palette.error),
          `${preset.id}.btn.error`
        ).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it('guarantees readable links and status button contrast across all built-in themes', () => {
    const manifests = builtinThemes.map(validateManifest);
    for (const manifest of manifests) {
      for (const scheme of ['light', 'dark'] as const) {
        const resolved = resolveTheme(manifest.id, manifests, scheme);
        const legacy = toLegacyTheme(resolved.palette);
        const palette = createThemeSemanticPalette(legacy, legacy.textColor!);
        const overrides = createThemeOverrides(
          legacy,
          legacy.textColor!,
          palette.controlBorder,
          palette.controlBorderHover
        );
        const label = `${manifest.id}/${scheme}`;
        const btn = overrides.Button!;

        expect(getContrastRatio(palette.link, palette.surface), label).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(palette.accentContrast, palette.accent),
          label
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(palette.warningContrast, palette.warning),
          label
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorInfo!, palette.info),
          `${label}.info`
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorSuccess!, palette.success),
          `${label}.success`
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorWarning!, palette.warning),
          `${label}.warning`
        ).toBeGreaterThanOrEqual(4.5);
        expect(
          getContrastRatio(btn.textColorError!, palette.error),
          `${label}.error`
        ).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it('guarantees readable ANSI contrast across all terminal theme presets', () => {
    const ansiKeys = [
      'black',
      'red',
      'green',
      'yellow',
      'blue',
      'magenta',
      'cyan',
      'white',
      'brightBlack',
      'brightRed',
      'brightGreen',
      'brightYellow',
      'brightBlue',
      'brightMagenta',
      'brightCyan',
      'brightWhite',
    ] as const;

    for (const preset of TERMINAL_THEME_PRESETS) {
      const bg = preset.theme.background!;
      expect(
        getContrastRatio(preset.theme.foreground!, bg),
        `${preset.id}.fg`
      ).toBeGreaterThanOrEqual(4.5);
      for (const key of ansiKeys) {
        const min = key === 'black' || key === 'brightBlack' ? 1.8 : 3.0;
        expect(
          getContrastRatio(preset.theme[key]!, bg),
          `${preset.id}.${key}`
        ).toBeGreaterThanOrEqual(min);
      }
    }
  });
});
