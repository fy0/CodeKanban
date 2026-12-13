import type { WebSessionRuntimeConfig } from '@/types/models';

export const AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT = 'api_key_auth_state_conflict';

export interface AgyAuthStateConflict {
  issue: typeof AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT;
  statePath: string;
}

export function resolveAgyAuthStateConflict(
  config: WebSessionRuntimeConfig | null | undefined
): AgyAuthStateConflict | null {
  if (
    config?.agyAuthRequired === true &&
    config.agyAuthIssue === AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT
  ) {
    return {
      issue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      statePath: String(config.agyAuthStatePath || '').trim(),
    };
  }
  return null;
}

export function createAgyAuthConflictPromptTracker() {
  let promptedKey: string | null = null;

  return {
    shouldPrompt(
      agent: string,
      config: WebSessionRuntimeConfig | null | undefined,
      force = false
    ): AgyAuthStateConflict | null {
      const conflict = resolveAgyAuthStateConflict(config);
      if (!conflict) {
        promptedKey = null;
        return null;
      }
      if (agent !== 'agy') {
        return null;
      }
      const key = `${conflict.issue}:${conflict.statePath}`;
      if (!force && promptedKey === key) {
        return null;
      }
      promptedKey = key;
      return conflict;
    },
    reset() {
      promptedKey = null;
    },
  };
}
