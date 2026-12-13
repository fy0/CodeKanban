import { describe, expect, it } from 'vitest';
import type { WebSessionRuntimeConfig } from '@/types/models';
import {
  AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
  createAgyAuthConflictPromptTracker,
  resolveAgyAuthStateConflict,
} from '@/components/web-session/agyAuthDiagnostics';

function makeRuntimeConfig(
  overrides: Partial<WebSessionRuntimeConfig> = {}
): WebSessionRuntimeConfig {
  return {
    contextWindowTokens: 0,
    compactLimitTokens: 0,
    source: 'unavailable',
    models: [],
    hasCodex: false,
    hasClaudeCode: false,
    hasAgy: true,
    supportsAgyWebSession: true,
    supportsWebSession: false,
    webSessionMinCodexVersion: '',
    supportsGoalMode: false,
    goalModeMinCodexVersion: '0.133.0',
    ...overrides,
  };
}

describe('resolveAgyAuthStateConflict', () => {
  it('detects api_key_auth_state_conflict only when agyAuthRequired is true', () => {
    const conflictConfig = makeRuntimeConfig({
      agyAuthRequired: true,
      agyAuthIssue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      agyAuthStatePath: 'C:\\Users\\demo\\.gemini\\antigravity-cli\\cache\\acp-auth-state.json',
    });

    expect(resolveAgyAuthStateConflict(conflictConfig)).toEqual({
      issue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      statePath: 'C:\\Users\\demo\\.gemini\\antigravity-cli\\cache\\acp-auth-state.json',
    });

    expect(
      resolveAgyAuthStateConflict(
        makeRuntimeConfig({
          agyAuthRequired: true,
        })
      )
    ).toBeNull();

    expect(
      resolveAgyAuthStateConflict(
        makeRuntimeConfig({
          agyAuthRequired: false,
          agyAuthIssue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
          agyAuthStatePath: '/tmp/acp-auth-state.json',
        })
      )
    ).toBeNull();
  });
});

describe('createAgyAuthConflictPromptTracker', () => {
  it('prompts once per active conflict for agy, re-prompts on force, and resets when cleared', () => {
    const tracker = createAgyAuthConflictPromptTracker();
    const conflictConfig = makeRuntimeConfig({
      agyAuthRequired: true,
      agyAuthIssue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      agyAuthStatePath: 'C:\\Users\\demo\\.gemini\\antigravity-cli\\cache\\acp-auth-state.json',
    });
    const cleanConfig = makeRuntimeConfig({
      agyAuthRequired: false,
      agyModels: [
        {
          model: 'gemini-2.5-pro',
          displayName: 'Gemini 2.5 Pro',
          defaultReasoningEffort: 'medium',
          supportedReasoningEfforts: ['low', 'medium', 'high', 'xhigh'],
          effortAdjustable: true,
        },
      ],
    });

    // Should not prompt while another agent is selected.
    expect(tracker.shouldPrompt('codex', conflictConfig)).toBeNull();

    // Prompts the first time agy is active with the conflict.
    expect(tracker.shouldPrompt('agy', conflictConfig)).toEqual({
      issue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      statePath: 'C:\\Users\\demo\\.gemini\\antigravity-cli\\cache\\acp-auth-state.json',
    });

    // Deduplicates repeated background refreshes for the same conflict.
    expect(tracker.shouldPrompt('agy', conflictConfig)).toBeNull();

    // Explicit manual refresh (force=true) prompts again.
    expect(tracker.shouldPrompt('agy', conflictConfig, true)).toEqual({
      issue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      statePath: 'C:\\Users\\demo\\.gemini\\antigravity-cli\\cache\\acp-auth-state.json',
    });

    // Once resolved, tracker resets and will prompt again if the conflict later returns.
    expect(tracker.shouldPrompt('agy', cleanConfig)).toBeNull();
    expect(tracker.shouldPrompt('agy', conflictConfig)).toEqual({
      issue: AGY_AUTH_ISSUE_API_KEY_STATE_CONFLICT,
      statePath: 'C:\\Users\\demo\\.gemini\\antigravity-cli\\cache\\acp-auth-state.json',
    });
  });
});
