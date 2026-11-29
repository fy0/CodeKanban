import { describe, expect, it } from 'vitest';

import {
  isPiRuntimeCapabilityPending,
  resolveWebSessionAgentCapability,
} from '../webSessionAgentCapabilities';
import type { WebSessionRuntimeConfig } from '@/types/models';

function legacyRuntimeConfig(): WebSessionRuntimeConfig {
  return {
    contextWindowTokens: 0,
    compactLimitTokens: 0,
    source: 'unavailable',
    models: [],
    hasCodex: true,
    hasClaudeCode: false,
    supportsWebSession: true,
    webSessionMinCodexVersion: '',
    supportsMultiAgentV2: true,
    supportsGoalMode: true,
    goalModeMinCodexVersion: '0.133.0',
  };
}

describe('web session agent capabilities', () => {
  it('prefers the provider-neutral agents map', () => {
    const config = legacyRuntimeConfig();
    config.agents = {
      pi: {
        installed: true,
        version: '0.84.1',
        supportsWebSession: true,
        supportsTree: true,
        supportsImages: true,
        supportsCompaction: true,
        supportsSteer: true,
        supportsFollowUp: true,
        supportsGoal: false,
        supportsSubAgentRegistry: false,
        permissionModes: [{ id: 'unrestricted', available: true }],
      },
    };

    const capability = resolveWebSessionAgentCapability(config, 'pi');
    expect(capability.installed).toBe(true);
    expect(capability.supportsTree).toBe(true);
    expect(capability.permissionModes).toEqual([{ id: 'unrestricted', available: true }]);
  });

  it('tracks only unresolved Pi capability probes as pending', () => {
    const config = legacyRuntimeConfig();

    expect(isPiRuntimeCapabilityPending(false, null)).toBe(true);
    expect(isPiRuntimeCapabilityPending(true, null)).toBe(false);

    config.capabilitiesRefreshing = true;
    expect(isPiRuntimeCapabilityPending(true, config)).toBe(true);

    config.piDiagnostics = 'not_installed';
    expect(isPiRuntimeCapabilityPending(true, config)).toBe(false);

    config.piDiagnostics = '';
    config.hasPi = true;
    config.supportsPiWebSession = true;
    expect(isPiRuntimeCapabilityPending(true, config)).toBe(false);

    config.hasPi = false;
    config.supportsPiWebSession = false;
    config.capabilitiesRefreshing = false;
    expect(isPiRuntimeCapabilityPending(true, config)).toBe(false);
  });

  it('prefers explicit AGY capabilities and falls back to legacy AGY fields', () => {
    const config = legacyRuntimeConfig();
    const features = {
      supportsImages: true,
      supportsSteer: true,
      supportsFollowUp: true,
      supportsCompaction: false,
    };
    config.hasAgy = false;
    config.agyVersion = 'legacy-agy';
    config.supportsAgyWebSession = false;
    config.agents = {
      agy: {
        ...features,
        installed: true,
        version: 'mapped-agy',
        supportsWebSession: true,
        supportsTree: false,
        supportsGoal: false,
        supportsSubAgentRegistry: false,
        permissionModes: [],
      },
    };
    expect(resolveWebSessionAgentCapability(config, 'agy')).toMatchObject({
      ...features,
      installed: true,
      version: 'mapped-agy',
      supportsWebSession: true,
    });

    delete config.agents.agy;
    expect(resolveWebSessionAgentCapability(config, 'agy').installed).toBe(false);
    config.hasAgy = true;
    expect(resolveWebSessionAgentCapability(config, 'agy').supportsWebSession).toBe(false);
    config.supportsAgyWebSession = true;
    expect(resolveWebSessionAgentCapability(config, 'agy')).toMatchObject({
      ...features,
      installed: true,
      version: 'legacy-agy',
      supportsWebSession: true,
    });
  });

  it('keeps old services compatible through legacy top-level fields', () => {
    const config = legacyRuntimeConfig();
    expect(resolveWebSessionAgentCapability(config, 'codex')).toMatchObject({
      installed: true,
      supportsWebSession: true,
      supportsGoal: true,
      supportsSubAgentRegistry: true,
    });
    expect(resolveWebSessionAgentCapability(config, 'claude').supportsWebSession).toBe(false);
    expect(resolveWebSessionAgentCapability(config, 'pi').supportsWebSession).toBe(false);

    config.hasDevin = true;
    config.devinVersion = '3000.10.27';
    config.supportsDevinWebSession = true;
    expect(resolveWebSessionAgentCapability(config, 'devin')).toMatchObject({
      installed: true,
      version: '3000.10.27',
      supportsWebSession: true,
      supportsSteer: false,
      supportsFollowUp: true,
      supportsSubAgentRegistry: false,
    });

    config.supportsDevinSubAgents = true;
    expect(resolveWebSessionAgentCapability(config, 'devin')).toMatchObject({
      supportsSubAgentRegistry: true,
    });

    config.hasPi = true;
    config.piVersion = '0.84.1';
    config.supportsPiWebSession = false;
    config.piRpcCompatible = true;
    expect(resolveWebSessionAgentCapability(config, 'pi')).toMatchObject({
      installed: true,
      version: '0.84.1',
      supportsWebSession: false,
      supportsTree: false,
      supportsCompaction: false,
      supportsSteer: false,
      supportsFollowUp: false,
    });

    config.supportsPiWebSession = true;
    expect(resolveWebSessionAgentCapability(config, 'pi')).toMatchObject({
      supportsWebSession: true,
      supportsTree: true,
      supportsImages: true,
      supportsCompaction: true,
      supportsSteer: true,
      supportsFollowUp: true,
    });
  });
});
