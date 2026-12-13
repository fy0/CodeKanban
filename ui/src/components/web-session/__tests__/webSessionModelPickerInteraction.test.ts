// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import WebSessionModelPicker from '../WebSessionModelPicker.vue';
import type { WebSessionCodexModelInfo } from '@/types/models';

vi.mock('@/composables/useLocale', () => ({ useLocale: () => ({ t: (key: string) => key }) }));

function mountPicker(isMobile = false) {
  const models: WebSessionCodexModelInfo[] = [
    {
      model: 'astra',
      displayName: 'Astra',
      defaultReasoningEffort: 'high',
      supportedReasoningEfforts: JSON.parse('["high","ultra","persistent"]'),
    },
    {
      model: 'sol',
      displayName: 'Sol',
      defaultReasoningEffort: 'low',
      supportedReasoningEfforts: ['low', 'high'],
    },
    {
      model: 'fixed',
      displayName: 'Fixed',
      defaultReasoningEffort: 'default',
      supportedReasoningEfforts: [],
    },
  ];
  const items = models.map(({ model, displayName }) => ({
    key: model,
    value: model,
    modelId: model,
    label: displayName,
  }));
  return mount(WebSessionModelPicker, {
    props: {
      show: true,
      isMobile,
      agent: 'codex',
      groups: [
        {
          key: 'codex-recent',
          label: 'Recent',
          items: [
            { ...items[0]!, key: 'recent-ultra', encodedEffort: 'ultra', removeKind: 'recent' },
            { ...items[1]!, key: 'recent-sol', encodedEffort: 'high', removeKind: 'recent' },
          ],
        },
        { key: 'codex-all', label: 'All', items },
      ],
      selectedModel: 'astra',
      selectedReasoningEffort: 'high',
      triggerModelLabel: 'Astra',
      codexModels: models,
      devinModels: [],
      piModels: [],
      agyModels: [],
      allowCustomModel: false,
      showReloadButton: false,
      modelReloading: false,
      authRequired: false,
      authConflict: false,
      authStateResetting: false,
      codexFastMode: false,
      codexFastModeUpdating: false,
      permissionLevel: 'default',
      permissionLevelOptions: [],
    },
    global: {
      stubs: {
        NPopover: { template: '<div><slot name="trigger"/><slot/></div>' },
        NIcon: true,
        NInput: { template: '<input />' },
        NButton: true,
        NTooltip: true,
        NSwitch: true,
        NSelect: true,
      },
    },
  });
}

describe('model picker interaction', () => {
  it('opens on a desktop click and keeps a model default distinct from a suggested effort', async () => {
    const picker = mountPicker();
    await picker.setProps({ show: false, selectedReasoningEffort: 'default' });
    const trigger = picker.get('.model-picker-trigger');
    await trigger.trigger('mouseenter');
    expect(picker.emitted('update:show')).toBeUndefined();
    expect(picker.find('.model-picker-trigger-effort').exists()).toBe(false);
    await trigger.trigger('click');
    expect(picker.emitted('update:show')).toEqual([[true]]);
  });

  it('lets the input method handle Escape before closing the picker', async () => {
    const picker = mountPicker();
    const input = picker.get('input');
    await input.trigger('compositionstart');
    await input.trigger('keydown', { key: 'Escape' });
    expect(picker.emitted('update:show')).toBeUndefined();
    await input.trigger('compositionend');
    await input.trigger('keydown', { key: 'Escape' });
    expect(picker.emitted('update:show')).toEqual([[false]]);
  });

  it('warns for a different model even at the same effort, and ignores Fast and effort changes', async () => {
    const picker = mountPicker();
    const [astra, sol] = picker.findAll('.model-picker-group:first-child .model-picker-model-item');
    const hasHint = () => picker.find('.model-picker-cache-hint').exists();
    expect(hasHint()).toBe(false);
    await picker.setProps({ codexFastMode: true });
    expect(hasHint()).toBe(false);
    await sol!.trigger('mouseenter');
    expect(hasHint()).toBe(true);
    await astra!.trigger('mouseenter');
    expect(hasHint()).toBe(false);
    expect(picker.emitted('select')).toBeUndefined();
  });

  it('shows the cache hint before a mobile tap applies a different recent model', () => {
    const picker = mountPicker(true);
    const [astra, sol] = picker.findAll('.model-picker-group:first-child .model-picker-model-item');
    expect(astra!.find('.model-picker-cache-tag').exists()).toBe(false);
    expect(sol!.find('.model-picker-cache-tag').exists()).toBe(true);
  });

  it('previews the saved effort on hover and applies it immediately on click', async () => {
    const picker = mountPicker();
    const recent = picker.get('.model-picker-model-item');
    await recent.trigger('mouseenter');
    expect(picker.get('.model-picker-effort-item.is-selected').text()).toBe('Ultra');
    expect(picker.get('.model-picker-trigger-effort').text()).toBe('High');
    expect(picker.findAll('.model-picker-effort-item').map(row => row.text())).toEqual([
      'High',
      'Ultra',
    ]);
    expect(picker.emitted('select')).toBeUndefined();
    await recent.trigger('click');
    expect(picker.emitted('select')).toEqual([[{ model: 'astra', reasoningEffort: 'ultra' }]]);
    expect(picker.emitted('update:show')).toEqual([[false]]);
  });

  it.each([false, true])(
    'waits for an effort after selecting a model (mobile = %s)',
    async isMobile => {
      const picker = mountPicker(isMobile);
      const [astra, sol] = picker.findAll(
        '.model-picker-group:last-child .model-picker-model-item'
      );
      await sol!.trigger('click');
      await astra!.trigger('mouseenter');
      expect(picker.get('.model-picker-effort-model').text()).toBe('Sol');
      expect(picker.find('.model-picker-cache-hint').exists()).toBe(true);
      expect(picker.get('.model-picker-trigger-model').text()).toBe('Astra');
      expect(picker.emitted('select')).toBeUndefined();
      expect(picker.emitted('update:show')).toBeUndefined();
      await picker.get('.model-picker-effort-item').trigger('click');
      expect(picker.emitted('select')).toEqual([[{ model: 'sol', reasoningEffort: 'low' }]]);
      expect(picker.emitted('update:show')).toEqual([[false]]);
    }
  );

  it('applies fixed models directly and shows the lightning icon only with Fast enabled', async () => {
    const picker = mountPicker();
    expect(picker.find('.model-picker-fast-icon').exists()).toBe(false);
    await picker.setProps({ codexFastMode: true });
    expect(picker.find('.model-picker-fast-icon + .model-picker-trigger-model').exists()).toBe(
      true
    );
    await picker
      .get('.model-picker-group:last-child .model-picker-model-item:last-child')
      .trigger('click');
    expect(picker.emitted('select')).toEqual([[{ model: 'fixed', reasoningEffort: 'default' }]]);
  });
});
