import { defineStore } from 'pinia';
import { ref } from 'vue';
import { http } from '@/api/http';
import type { DeveloperConfig } from '@/types/models';
import { cloneDeveloperConfig, sanitizeDeveloperConfig } from '@/utils/developerConfig';

type ServerDeveloperConfig = DeveloperConfig & {
  webSessionPromptCacheRenewal?: Record<string, unknown>;
};

type ItemResponse<T> = {
  item?: T;
};

export const useDeveloperConfigStore = defineStore('developerConfig', () => {
  const config = ref<DeveloperConfig>(sanitizeDeveloperConfig());
  const loaded = ref(false);
  const loading = ref(false);
  const saving = ref(false);
  const supportsAgyContextWindow = ref(false);
  let promptCacheRenewal: ServerDeveloperConfig['webSessionPromptCacheRenewal'];
  let loadPromise: Promise<DeveloperConfig> | null = null;

  async function load(force = false): Promise<DeveloperConfig> {
    if (loaded.value && !force) {
      return cloneDeveloperConfig(config.value);
    }
    if (loadPromise) {
      return loadPromise;
    }
    loadPromise = (async () => {
      loading.value = true;
      try {
        const response = await http
          .Get<ItemResponse<ServerDeveloperConfig>>('/system/developer-config', { cacheFor: 0 })
          .send(true);
        config.value = sanitizeDeveloperConfig(response?.item);
        supportsAgyContextWindow.value = response?.item?.webSessionAgyContextWindow !== undefined;
        promptCacheRenewal = response?.item?.webSessionPromptCacheRenewal;
        loaded.value = true;
        return cloneDeveloperConfig(config.value);
      } finally {
        loading.value = false;
        loadPromise = null;
      }
    })();
    return loadPromise;
  }

  async function update(value: DeveloperConfig): Promise<DeveloperConfig> {
    if (!loaded.value) {
      await load();
    }
    const normalized = sanitizeDeveloperConfig(value);
    // Older servers require the cache settings and reject unknown fields.
    const payload: ServerDeveloperConfig = { ...normalized };
    if (promptCacheRenewal) {
      payload.webSessionPromptCacheRenewal = promptCacheRenewal;
    }
    if (!supportsAgyContextWindow.value) {
      delete payload.webSessionAgyContextWindow;
    }
    saving.value = true;
    try {
      await http.Post('/system/developer-config/update', payload).send();
      config.value = cloneDeveloperConfig(normalized);
      loaded.value = true;
      return cloneDeveloperConfig(config.value);
    } finally {
      saving.value = false;
    }
  }

  return {
    config,
    loaded,
    loading,
    saving,
    supportsAgyContextWindow,
    load,
    update,
  };
});
