<template>
  <n-dropdown
    :id="menuId"
    v-model:show="menuOpen"
    class="theme-switcher-menu"
    scrollable
    :options="themeOptions"
    trigger="hover"
    @clickoutside="menuOpen = false"
    @select="handleSelect"
  >
    <n-button
      quaternary
      circle
      size="small"
      aria-label="Theme / 外观"
      aria-haspopup="menu"
      :aria-expanded="menuOpen"
      @click="menuOpen = true"
    >
      <template #icon>
        <n-icon size="18">
          <component :is="isDarkTheme ? MoonOutline : SunnyOutline" />
        </n-icon>
      </template>
    </n-button>
  </n-dropdown>
</template>

<script setup lang="ts">
import { computed, h, ref, useId } from 'vue';
import { useRouter } from 'vue-router';
import { useEventListener } from '@vueuse/core';
import { NIcon } from 'naive-ui';
import { MoonOutline, SunnyOutline, CheckmarkOutline } from '@vicons/ionicons5';
import { useSettingsStore } from '@/stores/settings';
import { useAppearanceStore } from '@/stores/appearance';
import { useLocale } from '@/composables/useLocale';
import { useUnifiedThemeChoices } from '@/composables/useUnifiedThemeChoices';
import { isDarkHex } from '@/utils/color';
import type { DropdownOption } from 'naive-ui';

const menuOpen = ref(false);

const { t, locale } = useLocale();
const appearance = useAppearanceStore();
const router = useRouter();
const settings = useSettingsStore();

const isDarkTheme = computed(() =>
  appearance.isClassic ? isDarkHex(settings.activeTheme.bodyColor) : appearance.scheme === 'dark'
);

// 渲染颜色圆点
const renderColorDot = (color: string) =>
  h('div', {
    style: {
      width: '12px',
      height: '12px',
      borderRadius: '50%',
      backgroundColor: color,
      border: '1px solid rgba(0, 0, 0, 0.1)',
    },
  });

// 渲染选中图标
const renderCheckIcon = () => h(NIcon, null, { default: () => h(CheckmarkOutline) });

const { choices, selectedKey, select, currentMode, changeMode } = useUnifiedThemeChoices();
const menuId = useId();

useEventListener('keydown', event => {
  if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;

  const viewport = document.getElementById(menuId)?.querySelector('.n-scrollbar-container');
  if (!viewport) return;

  // Wait for Naive UI's keyboard handler to update the highlighted option.
  requestAnimationFrame(() => {
    if (!event.defaultPrevented) return;
    const pending = viewport.querySelector('.n-dropdown-option-body--pending');
    if (!pending) return;

    const optionBounds = pending.getBoundingClientRect();
    const viewportBounds = viewport.getBoundingClientRect();
    if (optionBounds.bottom > viewportBounds.bottom) {
      viewport.scrollTop += optionBounds.bottom - viewportBounds.bottom;
    } else if (optionBounds.top < viewportBounds.top) {
      viewport.scrollTop += optionBounds.top - viewportBounds.top;
    }
  });
});

const themeOptions = computed<DropdownOption[]>(() => {
  return [
    {
      type: 'group',
      key: 'mode',
      label: locale.value === 'zh-CN' ? '明暗模式' : 'Color mode',
      children: ['light', 'dark', 'system'].map(value => ({
        label: value === 'system' ? t('theme.followSystem') : t(`theme.${value}`),
        key: value,
        icon: currentMode.value === value ? renderCheckIcon : undefined,
      })),
    },
    { type: 'divider', key: 'mode-divider' },
    {
      type: 'group',
      key: 'themes',
      label: locale.value === 'zh-CN' ? '主题' : 'Themes',
      children: choices.value.flatMap(choice => {
        const basicPreset = choice.key === 'preset:light' || choice.key === 'preset:dark';
        if (basicPreset && appearance.isClassic) return [];
        return [
          {
            label: basicPreset ? `Classic · ${choice.label}` : choice.label,
            key: choice.key,
            icon:
              selectedKey.value === choice.key
                ? renderCheckIcon
                : () => renderColorDot(choice.preview.accent),
          },
        ];
      }),
    },
    {
      type: 'divider',
      key: 'divider',
    },
    {
      key: 'appearance-settings',
      label: locale.value === 'zh-CN' ? '界面设置…' : 'Appearance settings…',
    },
  ];
});

const handleSelect = async (key: string) => {
  if (key.startsWith('theme:') || key.startsWith('preset:')) {
    if (selectedKey.value !== key) {
      select(key);
    }
    return;
  }
  if (key === 'appearance-settings') {
    await router.push({ name: 'settings', query: { section: 'theme' } });
    return;
  }
  if (key === 'light' || key === 'dark' || key === 'system') {
    changeMode(key);
  }
};
</script>

<style>
.theme-switcher-menu {
  max-height: min(360px, 60dvh);
}

.theme-switcher-menu .n-scrollbar-container {
  overscroll-behavior-y: contain;
}
</style>
