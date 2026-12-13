import { computed, nextTick, ref, watch } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import type { WebSessionAgent } from '@/types/models';
import { buildModelPickerGroups } from '../webSessionModelGroups';
import { filterUnifiedModelPickerGroups } from '../webSessionModelPicker';

function createPicker() {
  const currentSession = ref({
    id: 'session-1',
    agent: 'devin' as WebSessionAgent,
    model: 'swe-2-high',
    status: 'running',
    lastEventSeq: 1,
    totalOutputTokens: 100,
  });
  const runtimeConfig = ref({
    devinModels: [
      { model: 'swe-2-high', displayName: 'SWE-2 High', family: 'SWE-2' },
      { model: 'swe-2-max', displayName: 'SWE-2 Max', family: 'SWE-2' },
      { model: 'claude-medium', displayName: 'Claude Medium', family: 'Claude' },
    ],
  });
  const modelSearchQuery = ref('');
  const devinFrequentModelValues = ref(['swe-2-high']);
  const agent = computed(() => currentSession.value.agent);
  const activeModel = computed(() => currentSession.value.model);
  const groups = computed(() =>
    buildModelPickerGroups({
      agent: agent.value,
      activeModel: activeModel.value,
      catalog: runtimeConfig.value,
      recentValues: devinFrequentModelValues.value,
      customOptions: [],
      useCCR: false,
      t: key => key,
    })
  );
  const options = computed(() =>
    filterUnifiedModelPickerGroups(groups.value, modelSearchQuery.value)
  );
  return {
    currentSession,
    runtimeConfig,
    modelSearchQuery,
    devinFrequentModelValues,
    groups,
    options,
  };
}

describe('model picker during session updates', () => {
  it('keeps the open menu options stable across streaming session summaries', async () => {
    const { currentSession, groups } = createPicker();
    const initialGroups = groups.value;
    const onGroupsChange = vi.fn();
    const stop = watch(groups, onGroupsChange);

    for (let index = 2; index <= 5; index += 1) {
      currentSession.value = {
        ...currentSession.value,
        lastEventSeq: index,
        totalOutputTokens: index * 100,
        status: index === 5 ? 'done' : 'running',
      };
      await nextTick();
      expect(groups.value).toBe(initialGroups);
    }
    expect(onGroupsChange).not.toHaveBeenCalled();
    stop();
  });

  it('updates family options when the selected model changes', () => {
    const { currentSession, groups } = createPicker();
    const initialGroups = groups.value;
    currentSession.value = { ...currentSession.value, model: 'swe-2-max' };

    expect(groups.value).not.toBe(initialGroups);
    const all = groups.value.find(group => group.key === 'devin-all');
    expect(all?.items.map(item => item.modelId)).toContain('swe-2-max');
  });

  it('continues to update the menu for searches, recent models, and catalog refreshes', () => {
    const { modelSearchQuery, devinFrequentModelValues, runtimeConfig, options } = createPicker();
    const initialOptions = options.value;
    modelSearchQuery.value = 'Claude';
    expect(options.value).not.toBe(initialOptions);
    expect(options.value.flatMap(group => group.items)).toEqual([
      expect.objectContaining({ modelId: 'claude-medium' }),
    ]);

    modelSearchQuery.value = '';
    const unfilteredOptions = options.value;
    devinFrequentModelValues.value = ['claude-medium', 'swe-2-high'];
    expect(options.value).not.toBe(unfilteredOptions);
    const recent = options.value.find(group => group.key === 'devin-recent');
    expect(recent?.items[0]?.modelId).toBe('claude-medium');

    const recentOptions = options.value;
    runtimeConfig.value = {
      devinModels: [
        ...runtimeConfig.value.devinModels,
        { model: 'new-model', displayName: 'New model', family: 'New family' },
      ],
    };
    expect(options.value).not.toBe(recentOptions);
    expect(options.value.flatMap(group => group.items)).toContainEqual(
      expect.objectContaining({ modelId: 'new-model' })
    );
  });
});
