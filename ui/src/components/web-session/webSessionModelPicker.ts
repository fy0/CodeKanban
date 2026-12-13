import type {
  WebSessionAgent,
  WebSessionAgyModelInfo,
  WebSessionCodexModelInfo,
  WebSessionDevinModelInfo,
  WebSessionPiModelInfo,
  WebSessionReasoningEffort,
} from '@/types/models';
import {
  normalizeDevinModelOptionValue,
  resolveCodexReasoningEfforts,
  resolveDevinModelForReasoning,
  resolveDevinReasoningEfforts,
  resolvePiReasoningEfforts,
  type WebSessionModelBadge,
  type WebSessionModelOptionDetail,
} from './webSessionModelOptions';
import {
  formatAgyShortModelName,
  resolveAgyEffortForModel,
  resolveAgySupportedEfforts,
} from './webSessionAgyModelPicker';
import { parseCodexModelSelection } from './webSessionCodexModelPicker';

export interface UnifiedModelPickerItem {
  /** Unique key inside the picker list (may include codex effort suffix or devin dup prefix). */
  key: string;
  /** Raw option value emitted on click (may be a codex combo or devin duplicate value). */
  value: string;
  /** Underlying model ID used for effort resolution and selection matching. */
  modelId: string;
  /** Explicit effort encoded on the item (e.g. Codex recent combination). */
  encodedEffort?: WebSessionReasoningEffort;
  /** Display label in the menu list. */
  label: string;
  /** Optional accent label (e.g. effort tag in Codex recent, provider in Pi recent). */
  accentLabel?: string;
  /** Optional description (e.g. Free or cost). */
  description?: string;
  /** Optional badges (new, promo, beta). */
  badges?: WebSessionModelBadge[];
  /** Optional compact input price. */
  inputPrice?: string;
  /** Whether item can be removed (recent / custom). */
  removable?: boolean;
  /** Distinguish recent removal vs custom model removal. */
  removeKind?: 'recent' | 'custom';
  /** Extra search tokens. */
  searchText?: string;
  /** Rich metadata displayed subtly in the right pane footer when previewed. */
  detail?: WebSessionModelOptionDetail;
}

export interface UnifiedModelPickerGroup {
  key: string;
  label: string;
  items: UnifiedModelPickerItem[];
}

export interface UnifiedPickerEffortContext {
  agent: WebSessionAgent;
  codexModels: WebSessionCodexModelInfo[];
  devinModels: WebSessionDevinModelInfo[];
  piModels: WebSessionPiModelInfo[];
  agyModels: WebSessionAgyModelInfo[];
  agyDefaultModel?: string;
  agyDefaultEffort?: WebSessionReasoningEffort;
}

export const CLAUDE_SUPPORTED_REASONING_EFFORTS: WebSessionReasoningEffort[] = [
  'low',
  'medium',
  'high',
  'max',
];

export function formatUnifiedEffortLabel(
  agent: WebSessionAgent,
  effort: WebSessionReasoningEffort
): string {
  switch (effort) {
    case 'none':
      return 'Off';
    case 'minimal':
      return 'Minimal';
    case 'low':
      return 'Low';
    case 'medium':
      return 'Medium';
    case 'high':
      return 'High';
    case 'xhigh':
      return agent === 'agy' ? 'Extra' : 'Xhigh';
    case 'max':
      return 'Max';
    case 'ultra':
      return 'Ultra';
    default:
      return '';
  }
}

export function formatShortModelHeaderName(
  agent: WebSessionAgent,
  displayName: string,
  fallbackModelId = ''
): string {
  const source = (displayName || fallbackModelId).trim();
  if (!source) {
    return '';
  }
  if (agent === 'agy') {
    return formatAgyShortModelName(source, fallbackModelId);
  }
  if (agent === 'codex') {
    const stripped = source.replace(/^GPT-/i, '').trim();
    return stripped || source;
  }
  if (agent === 'pi') {
    const slash = source.lastIndexOf('/');
    const tail = slash >= 0 ? source.slice(slash + 1).trim() : source;
    return tail.replace(/^(Gemini|Claude|GPT-?)\s*/i, '').trim() || tail;
  }
  if (agent === 'devin') {
    return source.replace(/^(Claude|OpenAI|Anthropic)\s+/i, '').trim() || source;
  }
  return source;
}

export function resolveUnifiedModelIdFromOptionValue(
  agent: WebSessionAgent,
  optionValue: string
): { modelId: string; encodedEffort?: WebSessionReasoningEffort } {
  const raw = String(optionValue || '').trim();
  if (agent === 'codex') {
    const parsed = parseCodexModelSelection(raw);
    if (parsed) {
      return { modelId: parsed.model, encodedEffort: parsed.reasoningEffort };
    }
  }
  if (agent === 'devin') {
    return { modelId: normalizeDevinModelOptionValue(raw) };
  }
  return { modelId: raw };
}

export function resolveUnifiedSupportedEfforts(
  ctx: UnifiedPickerEffortContext,
  modelId: string
): WebSessionReasoningEffort[] {
  const normalized = modelId.trim();
  if (!normalized) {
    return [];
  }
  switch (ctx.agent) {
    case 'agy':
      return resolveAgySupportedEfforts(ctx.agyModels, normalized);
    case 'codex': {
      const supported = resolveCodexReasoningEfforts(normalized, ctx.codexModels);
      return supported ? supported.filter(effort => effort !== 'default') : [];
    }
    case 'claude':
      return [...CLAUDE_SUPPORTED_REASONING_EFFORTS];
    case 'devin': {
      const lower = normalized.toLowerCase();
      if (lower === 'adaptive' || lower.startsWith('fusion-')) {
        return [];
      }
      return resolveDevinReasoningEfforts(ctx.devinModels, normalized).filter(
        effort => effort !== 'default'
      );
    }
    case 'pi': {
      const efforts = resolvePiReasoningEfforts(ctx.piModels, normalized).filter(
        effort => effort !== 'default'
      );
      // Non-reasoning Pi models only return ['none']. Treat that as fixed/non-adjustable.
      if (efforts.length <= 1 && efforts[0] === 'none') {
        return [];
      }
      return efforts;
    }
  }
}

export function resolveUnifiedEffortForModel(
  ctx: UnifiedPickerEffortContext,
  modelId: string,
  preferredEffort?: WebSessionReasoningEffort | null
): WebSessionReasoningEffort {
  const normalized = modelId.trim();
  if (!normalized) {
    return 'default';
  }
  if (ctx.agent === 'agy') {
    return resolveAgyEffortForModel(
      ctx.agyModels,
      normalized,
      preferredEffort,
      ctx.agyDefaultModel,
      ctx.agyDefaultEffort
    );
  }
  const supported = resolveUnifiedSupportedEfforts(ctx, normalized);
  if (supported.length === 0) {
    return 'default';
  }
  if (preferredEffort && preferredEffort !== 'default' && supported.includes(preferredEffort)) {
    return preferredEffort;
  }
  if (ctx.agent === 'codex') {
    const entry = ctx.codexModels.find(
      item => item.model.trim().toLowerCase() === normalized.toLowerCase()
    );
    if (
      entry?.defaultReasoningEffort &&
      entry.defaultReasoningEffort !== 'default' &&
      supported.includes(entry.defaultReasoningEffort)
    ) {
      return entry.defaultReasoningEffort;
    }
    if (supported.includes('xhigh')) return 'xhigh';
    if (supported.includes('high')) return 'high';
    return supported[0];
  }
  if (ctx.agent === 'devin') {
    const entry = ctx.devinModels.find(item => item.model.trim() === normalized);
    if (
      entry?.defaultReasoningEffort &&
      entry.defaultReasoningEffort !== 'default' &&
      supported.includes(entry.defaultReasoningEffort)
    ) {
      return entry.defaultReasoningEffort;
    }
    if (supported.includes('high')) return 'high';
    return supported[0];
  }
  if (ctx.agent === 'claude') {
    return supported.includes('high') ? 'high' : supported[0];
  }
  // Pi
  if (supported.includes('medium')) return 'medium';
  if (supported.includes('high')) return 'high';
  return supported.find(effort => effort !== 'none') ?? supported[0];
}

export function resolveUnifiedSelectionForEffortClick(
  ctx: UnifiedPickerEffortContext,
  previewModelId: string,
  effort: WebSessionReasoningEffort
): { model: string; reasoningEffort: WebSessionReasoningEffort } {
  const normalizedModel = previewModelId.trim();
  if (ctx.agent === 'devin') {
    const resolvedModel = resolveDevinModelForReasoning(ctx.devinModels, normalizedModel, effort);
    return { model: resolvedModel, reasoningEffort: effort };
  }
  return { model: normalizedModel, reasoningEffort: effort };
}

export function isSameUnifiedModelFamily(
  ctx: UnifiedPickerEffortContext,
  leftModelId: string,
  rightModelId: string
): boolean {
  const left = leftModelId.trim();
  const right = rightModelId.trim();
  if (!left || !right) {
    return false;
  }
  if (left === right) {
    return true;
  }
  if (ctx.agent === 'devin') {
    const leftEntry = ctx.devinModels.find(item => item.model.trim() === left);
    const rightEntry = ctx.devinModels.find(item => item.model.trim() === right);
    if (leftEntry?.family && rightEntry?.family && leftEntry.family === rightEntry.family) {
      return true;
    }
  }
  return false;
}

export function shouldShowTriggerEffortLabel(modelLabel: string, effortLabel: string): boolean {
  const cleanEffort = effortLabel.trim();
  if (!cleanEffort) {
    return false;
  }
  const cleanModel = modelLabel.trim().toLowerCase();
  const target = cleanEffort.toLowerCase();
  if (
    cleanModel.endsWith(` ${target}`) ||
    cleanModel.endsWith(`(${target})`) ||
    cleanModel.endsWith(`-${target}`)
  ) {
    return false;
  }
  return true;
}

export function filterUnifiedModelPickerGroups(
  groups: UnifiedModelPickerGroup[],
  query: string
): UnifiedModelPickerGroup[] {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (terms.length === 0) {
    return groups.filter(group => group.items.length > 0);
  }
  return groups.flatMap(group => {
    const items = group.items.filter(item => {
      const haystack = [
        group.label,
        item.label,
        item.modelId,
        item.accentLabel,
        item.description,
        item.searchText,
      ]
        .filter(Boolean)
        .join(' ')
        .toLowerCase();
      return terms.every(term => haystack.includes(term));
    });
    return items.length > 0 ? [{ ...group, items }] : [];
  });
}
