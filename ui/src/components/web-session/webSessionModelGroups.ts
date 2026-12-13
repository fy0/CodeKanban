import type { WebSessionAgent, WebSessionRuntimeConfig } from '@/types/models';
import { resolveCodexModelOptionGroups } from './webSessionCodexModelPicker';
import {
  CLAUDE_MODEL_OPTIONS,
  DEVIN_MODEL_OPTIONS,
  duplicateDevinModelOptionValue,
  resolveAgyModelOptions,
  resolveCCRModelOptions,
  resolveDevinModelOptionGroups,
  resolveDevinSpecialModelOptions,
  resolvePiModelOptionGroups,
  type WebSessionModelOption,
  type WebSessionModelOptionGroup,
} from './webSessionModelOptions';
import {
  formatUnifiedEffortLabel,
  resolveUnifiedModelIdFromOptionValue,
  type UnifiedModelPickerGroup,
  type UnifiedModelPickerItem,
} from './webSessionModelPicker';

interface ModelPickerInput {
  agent: WebSessionAgent;
  activeModel: string;
  catalog: Partial<WebSessionRuntimeConfig>;
  recentValues: string[];
  customOptions: WebSessionModelOption[];
  useCCR: boolean;
  t: (key: string) => string;
}

function toUnifiedModelPickerItem(
  agent: WebSessionAgent,
  option: WebSessionModelOption,
  groupKey: string,
  removeKind?: 'recent' | 'custom'
): UnifiedModelPickerItem {
  const { modelId, encodedEffort } = resolveUnifiedModelIdFromOptionValue(agent, option.value);
  return {
    key: `${groupKey}:${option.value}`,
    value: option.value,
    modelId,
    encodedEffort,
    label: String(option.menuLabel ?? option.label ?? modelId),
    accentLabel: option.accentLabel,
    description: option.description,
    badges: option.badges,
    inputPrice: option.inputPrice,
    removable: !!removeKind,
    removeKind,
    searchText: option.searchText ?? option.modelDescription,
    detail: option.detail,
  };
}

function modelOptionGroups({
  agent,
  activeModel,
  catalog,
  recentValues,
  customOptions,
  useCCR,
  t,
}: ModelPickerInput): WebSessionModelOptionGroup[] {
  const current = activeModel.trim();
  const recent = t('webSession.recentlyUsedModels');
  const all = t('webSession.allModels');

  function singleGroup(
    key: string,
    builtin: WebSessionModelOption[]
  ): WebSessionModelOptionGroup[] {
    const children = [...builtin, ...customOptions];
    if (current && !children.some(option => option.value === current)) {
      children.push({ label: current, value: current });
    }
    return [{ type: 'group', key, label: '', children }];
  }

  switch (agent) {
    case 'claude': {
      const ccr = useCCR ? resolveCCRModelOptions(catalog.ccrModels ?? []) : [];
      return singleGroup('claude-models', ccr.length ? ccr : CLAUDE_MODEL_OPTIONS);
    }
    case 'agy':
      return singleGroup('agy-models', resolveAgyModelOptions(catalog.agyModels ?? []));
    case 'codex':
      return resolveCodexModelOptionGroups({
        models: catalog.models,
        customModels: customOptions.map(option => option.value),
        currentModel: current,
        recentValues,
        labels: { recent, all },
        effortLabel: effort => formatUnifiedEffortLabel(agent, effort) || t('common.default'),
      });
    case 'pi': {
      const groups = resolvePiModelOptionGroups(catalog.piModels ?? [], recentValues, recent);
      if (
        current &&
        !groups.some(group => group.children.some(option => option.value === current))
      ) {
        const slash = current.indexOf('/');
        const provider = slash > 0 ? current.slice(0, slash) : t('common.current');
        const group = groups.find(item => item.label === provider && item.key !== 'pi-recent');
        const option = { label: current, value: current };
        if (group) group.children.push(option);
        else
          groups.push({
            type: 'group',
            key: 'pi-provider-current-' + provider,
            label: provider,
            children: [option],
          });
      }
      return groups;
    }
    case 'devin': {
      const models = catalog.devinModels ?? [];
      if (!models.some(model => model.model.trim())) {
        return singleGroup('devin-fallback', DEVIN_MODEL_OPTIONS);
      }
      const groups = resolveDevinModelOptionGroups(models, recentValues, current, {
        recent,
        all,
        recommended: t('webSession.recommendedModels'),
      });
      const special = resolveDevinSpecialModelOptions(models, current);
      if (special.length) {
        const used = new Set(
          groups.find(group => group.key === 'devin-recent')?.children.map(item => item.value)
        );
        groups.unshift({
          type: 'group',
          key: 'devin-special',
          label: '',
          children: special.map(option =>
            used.has(option.value)
              ? { ...option, value: duplicateDevinModelOptionValue(option.value) }
              : option
          ),
        });
      }
      if (customOptions.length) {
        groups.push({
          type: 'group',
          key: 'devin-custom',
          label: t('webSession.customModel'),
          children: customOptions,
        });
      }
      return groups;
    }
  }
}

export function buildModelPickerGroups(input: ModelPickerInput): UnifiedModelPickerGroup[] {
  const custom = new Set(input.customOptions.map(option => option.value));
  return modelOptionGroups(input).map(({ key, label, children }) => ({
    key,
    label,
    items: children.map(option =>
      toUnifiedModelPickerItem(
        input.agent,
        option,
        key,
        option.removable ? 'recent' : custom.has(option.value) ? 'custom' : undefined
      )
    ),
  }));
}
