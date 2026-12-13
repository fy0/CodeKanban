import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { getMethodMock, getSendMock, postMethodMock, postSendMock } = vi.hoisted(() => {
  const getSendMock = vi.fn();
  const postSendMock = vi.fn();
  return {
    getMethodMock: vi.fn(() => ({ send: getSendMock })),
    getSendMock,
    postMethodMock: vi.fn(() => ({ send: postSendMock })),
    postSendMock,
  };
});

vi.mock('@/api/http', () => ({
  http: {
    Get: getMethodMock,
    Post: postMethodMock,
  },
}));

import { useDeveloperConfigStore } from '@/stores/developerConfig';
import { sanitizeDeveloperConfig } from '@/utils/developerConfig';

describe('developer config store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    getMethodMock.mockClear();
    getSendMock.mockReset();
    postMethodMock.mockClear();
    postSendMock.mockReset();
  });

  it('loads and caches normalized server defaults', async () => {
    getSendMock.mockResolvedValue({
      item: {
        webSessionCodexClientName: ' custom-client ',
        webSessionCodexDefaultModel: ' custom-model ',
        webSessionCodexDefaultReasoningEffort: 'HIGH',
        webSessionCodexDefaultPermissionLevel: 'YOLO',
      },
    });
    const store = useDeveloperConfigStore();

    await store.load();
    await store.load();

    expect(getMethodMock).toHaveBeenCalledTimes(1);
    expect(store.config.webSessionCodexDefaultModel).toBe('custom-model');
    expect(store.config.webSessionCodexClientName).toBe('custom-client');
    expect(store.config.webSessionCodexDefaultReasoningEffort).toBe('high');
    expect(store.config.webSessionCodexDefaultPermissionLevel).toBe('yolo');
    expect(store.loaded).toBe(true);
  });

  it('preserves cache settings and skips unsupported fields on older servers', async () => {
    const renewal = { intervalSeconds: 900, sampleTimeoutSeconds: 30, failureBackoffSeconds: 480 };
    getSendMock.mockResolvedValue({ item: { webSessionPromptCacheRenewal: renewal } });
    const store = useDeveloperConfigStore();
    const config = await store.load();

    await store.update({ ...config, webSessionCodexClientName: 'codex-tui' });

    expect(store.supportsAgyContextWindow).toBe(false);
    expect(postMethodMock).toHaveBeenCalledWith(
      '/system/developer-config/update',
      expect.objectContaining({
        webSessionCodexClientName: 'codex-tui',
        webSessionPromptCacheRenewal: renewal,
      })
    );
    expect(postMethodMock).toHaveBeenCalledWith(
      '/system/developer-config/update',
      expect.not.objectContaining({ webSessionAgyContextWindow: expect.anything() })
    );
  });

  it('updates the shared snapshot used by all mounted consumers', async () => {
    getSendMock.mockResolvedValue({ item: { webSessionAgyContextWindow: 0 } });
    postSendMock.mockResolvedValue({ message: 'ok' });
    const store = useDeveloperConfigStore();
    const next = sanitizeDeveloperConfig({
      webSessionCodexClientName: 'custom-client',
      webSessionCodexDefaultModel: 'gpt-5.6-terra',
      webSessionCodexDefaultReasoningEffort: 'max',
      webSessionCodexDefaultPermissionLevel: 'standard',
    });

    await store.update(next);

    expect(postMethodMock).toHaveBeenCalledWith('/system/developer-config/update', next);
    expect(store.config.webSessionCodexDefaultModel).toBe('gpt-5.6-terra');
    expect(store.config.webSessionCodexClientName).toBe('custom-client');
    expect(store.config.webSessionCodexDefaultReasoningEffort).toBe('max');
    expect(store.config.webSessionCodexDefaultPermissionLevel).toBe('standard');
  });
});
