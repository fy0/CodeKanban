import type { LayoutTokens } from './core';

export type ChatLayoutPresetId = 'classic' | 'hybrid' | 'modern';

export type ChatLayoutPresetPatch = Pick<
  LayoutTokens,
  'messageStyle' | 'tabStyle' | 'composerStyle' | 'chatWidth' | 'chatTextSize' | 'radius'
>;

export const CHAT_LAYOUT_PRESETS: Record<ChatLayoutPresetId, ChatLayoutPresetPatch> = {
  classic: {
    messageStyle: 'card',
    tabStyle: 'classic',
    composerStyle: 'docked',
    chatWidth: 'full',
    chatTextSize: 'large',
    radius: 4,
  },
  hybrid: {
    messageStyle: 'editorial',
    tabStyle: 'classic',
    composerStyle: 'docked',
    chatWidth: 'full',
    chatTextSize: 'large',
    radius: 4,
  },
  modern: {
    messageStyle: 'editorial',
    tabStyle: 'modern',
    composerStyle: 'floating',
    chatWidth: 'constrained',
    chatTextSize: 'small',
    radius: 10,
  },
};

export function matchesChatLayoutPreset(
  layout: ChatLayoutPresetPatch,
  presetId: ChatLayoutPresetId
): boolean {
  const preset = CHAT_LAYOUT_PRESETS[presetId];
  return (
    layout.messageStyle === preset.messageStyle &&
    layout.tabStyle === preset.tabStyle &&
    layout.composerStyle === preset.composerStyle &&
    layout.chatWidth === preset.chatWidth &&
    layout.chatTextSize === preset.chatTextSize &&
    layout.radius === preset.radius
  );
}
