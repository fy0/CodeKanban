/// <reference lib="es2022.intl" />
import { resolveProjectBadgeLabel } from '@/utils/projectBadge';

export const PROJECT_ICONS_KEY = 'workspace-left-project-icons';
const segmenter = typeof Intl.Segmenter === 'function' ? new Intl.Segmenter() : null;

// A single word uses its ends (codekanban → CN). Separated names use the
// initials of the first and last words (go-template-gorm → GG).
export function resolveSidebarInitials(name: string): string {
  const first = resolveProjectBadgeLabel(name);
  if (!/^[A-Z0-9]$/.test(first)) return first;

  const words = name.match(/[\p{L}\p{N}]+/gu) ?? [];
  const last = words[words.length - 1] ?? '';
  const second = words.length > 1 ? last.charAt(0) : last.length > 1 ? last.slice(-1) : '';
  return /^[a-z0-9]$/i.test(second) ? first + second.toUpperCase() : first;
}

export function isProjectIconImage(value: string) {
  return value.startsWith('data:image/png;base64,');
}

export function projectIconKind(text: string) {
  if (!text) return 'auto';
  if (isProjectIconImage(text)) return 'image';
  if (text.length > 64 || /[\s\p{Cc}]/u.test(text)) return 'invalid';

  // Count a combined emoji, including skin tone or a ZWJ sequence, as one icon.
  const length = segmenter ? Array.from(segmenter.segment(text)).length : Array.from(text).length;
  if (length > 2) return 'invalid';
  if (/\p{Extended_Pictographic}|\p{Regional_Indicator}|\u20e3/u.test(text)) {
    return length === 1 ? 'emoji' : 'invalid';
  }
  if (length === 1) return 'single';
  return /^[a-z0-9]{2}$/i.test(text) ? 'pair' : 'invalid';
}

export async function readProjectIcon(file: File) {
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type)) {
    throw new Error('Unsupported project icon format');
  }
  const image = await createImageBitmap(file);
  try {
    // Keep a small local thumbnail, including transparency, for high-DPI displays.
    const size = 48;
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = size;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('Canvas unavailable');
    const scale = size / Math.max(image.width, image.height);
    const w = image.width * scale;
    const h = image.height * scale;
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(image, (size - w) / 2, (size - h) / 2, w, h);
    return canvas.toDataURL('image/png');
  } finally {
    image.close();
  }
}
