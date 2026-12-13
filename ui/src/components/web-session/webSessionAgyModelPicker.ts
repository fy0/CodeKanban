import { WEB_SESSION_REASONING_EFFORTS } from '@/constants/webSessionDefaults';
import type { WebSessionAgyModelInfo, WebSessionReasoningEffort } from '@/types/models';

export interface AgyDefaultSelectionInput {
  models: WebSessionAgyModelInfo[];
  runtimeDefaultModel?: string | null;
  runtimeDefaultEffort?: WebSessionReasoningEffort | string | null;
  configuredModel?: string | null;
  configuredEffort?: string | null;
}

export interface AgyResolvedSelection {
  model: string;
  reasoningEffort: WebSessionReasoningEffort;
}

export const FALLBACK_AGY_REASONING_EFFORTS: WebSessionReasoningEffort[] = [
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
];

function normalizeEffortValue(value?: string | null): WebSessionReasoningEffort | null {
  const normalized = value?.trim().toLowerCase();
  return (
    WEB_SESSION_REASONING_EFFORTS.find(effort => effort !== 'default' && effort === normalized) ??
    null
  );
}

export function resolveAgySupportedEfforts(
  models: WebSessionAgyModelInfo[],
  selectedModel: string
): WebSessionReasoningEffort[] {
  const normalizedModel = selectedModel.trim();
  if (!normalizedModel) {
    return [];
  }
  const entry = models.find(item => item.model === normalizedModel);
  if (entry?.effortAdjustable === false) {
    return [];
  }
  if (entry?.supportedReasoningEfforts?.length) {
    return [...new Set(entry.supportedReasoningEfforts.filter(effort => effort !== 'default'))];
  }
  return [...FALLBACK_AGY_REASONING_EFFORTS];
}

export function resolveAgyEffortForModel(
  models: WebSessionAgyModelInfo[],
  model: string,
  preferredEffort?: WebSessionReasoningEffort | string | null,
  runtimeDefaultModel?: string | null,
  runtimeDefaultEffort?: WebSessionReasoningEffort | string | null
): WebSessionReasoningEffort {
  const normalizedModel = model.trim();
  const supported = resolveAgySupportedEfforts(models, normalizedModel);
  if (supported.length === 0) {
    return 'default';
  }
  const preferred = normalizeEffortValue(preferredEffort);
  if (preferred && supported.includes(preferred)) {
    return preferred;
  }
  const normalizedRuntimeModel = String(runtimeDefaultModel || '').trim();
  const runtimeEffort = normalizeEffortValue(runtimeDefaultEffort);
  if (
    normalizedRuntimeModel &&
    normalizedModel === normalizedRuntimeModel &&
    runtimeEffort &&
    supported.includes(runtimeEffort)
  ) {
    return runtimeEffort;
  }
  const entry = models.find(item => item.model === normalizedModel);
  const modelDefault = normalizeEffortValue(entry?.defaultReasoningEffort);
  if (modelDefault && supported.includes(modelDefault)) {
    return modelDefault;
  }
  if (supported.includes('medium')) {
    return 'medium';
  }
  return supported[0];
}

export function resolveAgyDefaultSelection({
  models,
  runtimeDefaultModel,
  runtimeDefaultEffort,
  configuredModel,
  configuredEffort,
}: AgyDefaultSelectionInput): AgyResolvedSelection {
  const trimmedConfiguredModel = String(configuredModel || '').trim();
  const hasConfiguredModel =
    trimmedConfiguredModel !== '' && trimmedConfiguredModel.toLowerCase() !== 'default';
  const trimmedRuntimeModel = String(runtimeDefaultModel || '').trim();
  const firstCatalogModel = models.find(item => item.model.trim())?.model.trim() || '';

  const model = hasConfiguredModel
    ? trimmedConfiguredModel
    : trimmedRuntimeModel || firstCatalogModel;

  const preferredEffort = normalizeEffortValue(configuredEffort);
  if (!model) {
    return { model: '', reasoningEffort: preferredEffort ?? 'default' };
  }

  return {
    model,
    reasoningEffort: resolveAgyEffortForModel(
      models,
      model,
      preferredEffort,
      trimmedRuntimeModel,
      runtimeDefaultEffort
    ),
  };
}

export function formatAgyShortModelName(displayName: string, fallbackModelId = ''): string {
  const source = (displayName || fallbackModelId).trim();
  if (!source) {
    return '';
  }
  const stripped = source.replace(/^(Gemini|Claude)\s+/i, '').trim();
  return stripped || source;
}
