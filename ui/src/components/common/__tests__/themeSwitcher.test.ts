// @vitest-environment happy-dom
import { enableAutoUnmount, mount } from '@vue/test-utils';
import { NButton, NDropdown, NIcon } from 'naive-ui';
import { createPinia } from 'pinia';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useAppearanceStore } from '@/stores/appearance';
import { useSettingsStore } from '@/stores/settings';
import ThemeSwitcher from '../ThemeSwitcher.vue';

vi.mock('vue-router', () => ({ useRouter: () => ({}) }));
vi.mock('@/composables/useLocale', () => ({
  useLocale: () => ({ locale: { value: 'en-US' }, t: (key: string) => key }),
}));

enableAutoUnmount(afterEach);
afterEach(() => localStorage.clear());

describe('ThemeSwitcher', () => {
  it.each(['classic', 'studio', 'forge', 'tide', 'aether'])(
    'opens the menu without changing %s and applies modes within the theme',
    async id => {
      const pinia = createPinia();
      const appearance = useAppearanceStore(pinia);
      const settings = useSettingsStore(pinia);
      appearance.selectTheme(id);
      const wrapper = mount(ThemeSwitcher, {
        global: { plugins: [pinia], components: { NButton, NDropdown, NIcon } },
      });
      const dropdown = wrapper.getComponent(NDropdown);
      const button = wrapper.get('button');
      for (const mode of ['dark', 'light', 'system'] as const) {
        const before = appearance.snapshot();
        const preset = settings.currentPresetId;
        await button.trigger('click');
        expect(dropdown.props('show')).toBe(true);
        expect(appearance.snapshot()).toEqual(before);
        expect(settings.currentPresetId).toBe(preset);
        dropdown.vm.$emit('select', mode);
        dropdown.vm.$emit('update:show', false);
        await wrapper.vm.$nextTick();
        expect(appearance.themeId).toBe(id);
        expect(appearance.mode).toBe(mode);
        if (id === 'classic') {
          expect(settings.followSystemTheme).toBe(mode === 'system');
          if (mode !== 'system') expect(settings.currentPresetId).toBe(mode);
        }
      }
    }
  );
});
