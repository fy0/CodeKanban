import { sessionContextWindowPresets } from '@/constants/webSessionDefaults';
import type { WebSessionAgent } from '@/types/models';

export function supportsSessionContextWindowSetting(agent?: string | null): boolean {
  return sessionContextWindowPresets(agent).length > 0;
}

export function contextWindowOptions(defaultLabel: string, agent: WebSessionAgent = 'codex') {
  return sessionContextWindowPresets(agent).map(value => ({
    label: value === 0 ? defaultLabel : value === 1000000 ? '1M' : value / 1000 + 'K',
    value,
  }));
}

export function contextWindowPending(setting: number, applied: number | null | undefined) {
  return applied == null ? setting !== 0 : setting !== applied;
}
