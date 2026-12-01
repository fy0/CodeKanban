import { highlightSingleCodeLine } from '@/utils/markdown';

export type DiffLineType = 'context' | 'add' | 'del' | 'meta';

export interface DiffInlineSegment {
  text: string;
  changed: boolean;
}

export interface ParsedDiffLine {
  type: DiffLineType;
  content: string;
  oldLine: number | null;
  newLine: number | null;
  /** Word/char segments when paired with an opposite change line. */
  segments?: DiffInlineSegment[];
  /** Highlighted HTML when no inline diff emphasis overrides it. */
  highlightedHtml?: string;
}

export interface ParsedDiffSplitRow {
  key: string;
  left: ParsedDiffLine | null;
  right: ParsedDiffLine | null;
}

export interface ParsedDiffHunk {
  id: string;
  header: string;
  contextHeading: string;
  oldStart: number;
  oldCount: number;
  newStart: number;
  newCount: number;
  lines: ParsedDiffLine[];
  splitRows: ParsedDiffSplitRow[];
}

export interface ParsedUnifiedDiff {
  hunks: ParsedDiffHunk[];
  additions: number;
  deletions: number;
  isBinary: boolean;
}

const HUNK_HEADER_RE = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$/;
const INLINE_DIFF_MAX_LINE_LENGTH = 600;

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

/**
 * Compute fast prefix/suffix-trimmed inline change highlights between two
 * modified lines so readers immediately see which tokens changed.
 */
export function computeInlineLineDiff(
  oldText: string,
  newText: string
): { oldSegments: DiffInlineSegment[]; newSegments: DiffInlineSegment[] } | null {
  if (
    !oldText ||
    !newText ||
    oldText === newText ||
    oldText.length > INLINE_DIFF_MAX_LINE_LENGTH ||
    newText.length > INLINE_DIFF_MAX_LINE_LENGTH
  ) {
    return null;
  }

  let prefix = 0;
  const maxPrefix = Math.min(oldText.length, newText.length);
  while (prefix < maxPrefix && oldText.charCodeAt(prefix) === newText.charCodeAt(prefix)) {
    prefix += 1;
  }

  let suffix = 0;
  const maxSuffix = Math.min(oldText.length - prefix, newText.length - prefix);
  while (
    suffix < maxSuffix &&
    oldText.charCodeAt(oldText.length - 1 - suffix) ===
      newText.charCodeAt(newText.length - 1 - suffix)
  ) {
    suffix += 1;
  }

  // Expand changed slice slightly to word boundaries when prefix/suffix cuts mid-word.
  const isWordChar = (ch: string) => /[A-Za-z0-9_$]/.test(ch);
  while (
    prefix > 0 &&
    isWordChar(oldText[prefix - 1]!) &&
    ((prefix < oldText.length - suffix && isWordChar(oldText[prefix]!)) ||
      (prefix < newText.length - suffix && isWordChar(newText[prefix]!)))
  ) {
    prefix -= 1;
  }
  while (
    suffix > 0 &&
    isWordChar(oldText[oldText.length - suffix]!) &&
    ((oldText.length - suffix > prefix && isWordChar(oldText[oldText.length - suffix - 1]!)) ||
      (newText.length - suffix > prefix && isWordChar(newText[newText.length - suffix - 1]!)))
  ) {
    suffix -= 1;
  }

  const oldChangedLen = oldText.length - prefix - suffix;
  const newChangedLen = newText.length - prefix - suffix;
  // Skip highlighting if almost the entire line changed — full-line color is cleaner.
  const sharedLen = prefix + suffix;
  if (sharedLen < 3 || (oldChangedLen === oldText.length && newChangedLen === newText.length)) {
    return null;
  }

  const build = (source: string, changedLen: number): DiffInlineSegment[] => {
    const segs: DiffInlineSegment[] = [];
    if (prefix > 0) {
      segs.push({ text: source.slice(0, prefix), changed: false });
    }
    if (changedLen > 0) {
      segs.push({ text: source.slice(prefix, prefix + changedLen), changed: true });
    }
    if (suffix > 0) {
      segs.push({ text: source.slice(source.length - suffix), changed: false });
    }
    return segs;
  };

  return {
    oldSegments: build(oldText, oldChangedLen),
    newSegments: build(newText, newChangedLen),
  };
}

export function renderDiffLineHtml(line: ParsedDiffLine, language: string): string {
  if (line.segments && line.segments.length > 0) {
    return line.segments
      .map(seg => {
        const inner = language
          ? highlightSingleCodeLine(seg.text, language)
          : escapeHtml(seg.text);
        return seg.changed ? `<mark class="diff-inline-mark">${inner}</mark>` : inner;
      })
      .join('');
  }
  return language ? highlightSingleCodeLine(line.content, language) : escapeHtml(line.content);
}

function buildSplitRowsAndInlineDiffs(
  hunkId: string,
  lines: ParsedDiffLine[],
  language: string
): ParsedDiffSplitRow[] {
  const rows: ParsedDiffSplitRow[] = [];
  let index = 0;

  while (index < lines.length) {
    const current = lines[index]!;
    if (current.type === 'context' || current.type === 'meta') {
      current.highlightedHtml = renderDiffLineHtml(current, language);
      rows.push({
        key: `${hunkId}:c:${index}`,
        left: current,
        right: current.type === 'context' ? current : null,
      });
      index += 1;
      continue;
    }

    const delGroup: ParsedDiffLine[] = [];
    const addGroup: ParsedDiffLine[] = [];
    while (index < lines.length && lines[index]!.type === 'del') {
      delGroup.push(lines[index]!);
      index += 1;
    }
    while (index < lines.length && lines[index]!.type === 'add') {
      addGroup.push(lines[index]!);
      index += 1;
    }

    const pairCount = Math.min(delGroup.length, addGroup.length);
    for (let p = 0; p < pairCount; p += 1) {
      const delLine = delGroup[p]!;
      const addLine = addGroup[p]!;
      const inline = computeInlineLineDiff(delLine.content, addLine.content);
      if (inline) {
        delLine.segments = inline.oldSegments;
        addLine.segments = inline.newSegments;
      }
    }

    const maxGroup = Math.max(delGroup.length, addGroup.length);
    for (let k = 0; k < maxGroup; k += 1) {
      const left = delGroup[k] ?? null;
      const right = addGroup[k] ?? null;
      if (left) {
        left.highlightedHtml = renderDiffLineHtml(left, language);
      }
      if (right) {
        right.highlightedHtml = renderDiffLineHtml(right, language);
      }
      rows.push({
        key: `${hunkId}:m:${index}:${k}`,
        left,
        right,
      });
    }
  }

  return rows;
}

export function parseUnifiedDiff(diffText: string, language = ''): ParsedUnifiedDiff {
  const normalized = diffText.replace(/\r\n/g, '\n');
  const rawLines = normalized.split('\n');
  // Trim single trailing empty line produced by trailing newline.
  if (rawLines.length > 0 && rawLines[rawLines.length - 1] === '') {
    rawLines.pop();
  }

  const hunks: ParsedDiffHunk[] = [];
  let additions = 0;
  let deletions = 0;
  let isBinary = false;
  let currentHunk: ParsedDiffHunk | null = null;
  let oldLine = 0;
  let newLine = 0;

  for (const raw of rawLines) {
    if (raw.startsWith('Binary files ') || raw === 'GIT binary patch') {
      isBinary = true;
      continue;
    }
    const headerMatch = HUNK_HEADER_RE.exec(raw);
    if (headerMatch) {
      oldLine = Number.parseInt(headerMatch[1] ?? '0', 10);
      const oldCount = Number.parseInt(headerMatch[2] ?? '1', 10);
      newLine = Number.parseInt(headerMatch[3] ?? '0', 10);
      const newCount = Number.parseInt(headerMatch[4] ?? '1', 10);
      const contextHeading = (headerMatch[5] ?? '').trim();
      currentHunk = {
        id: `hunk-${hunks.length}`,
        header: raw,
        contextHeading,
        oldStart: oldLine,
        oldCount,
        newStart: newLine,
        newCount,
        lines: [],
        splitRows: [],
      };
      hunks.push(currentHunk);
      continue;
    }

    if (!currentHunk) {
      continue;
    }

    if (raw.startsWith('+')) {
      additions += 1;
      currentHunk.lines.push({
        type: 'add',
        content: raw.slice(1),
        oldLine: null,
        newLine,
      });
      newLine += 1;
    } else if (raw.startsWith('-')) {
      deletions += 1;
      currentHunk.lines.push({
        type: 'del',
        content: raw.slice(1),
        oldLine,
        newLine: null,
      });
      oldLine += 1;
    } else if (raw.startsWith('\\')) {
      currentHunk.lines.push({
        type: 'meta',
        content: raw,
        oldLine: null,
        newLine: null,
      });
    } else {
      const content = raw.startsWith(' ') ? raw.slice(1) : raw;
      currentHunk.lines.push({
        type: 'context',
        content,
        oldLine,
        newLine,
      });
      oldLine += 1;
      newLine += 1;
    }
  }

  for (const hunk of hunks) {
    hunk.splitRows = buildSplitRowsAndInlineDiffs(hunk.id, hunk.lines, language);
  }

  return { hunks, additions, deletions, isBinary };
}

/**
 * Synthesize a clean pure-addition parsed diff from a newly created / untracked
 * text file so users can review untracked files directly in Diff mode.
 */
export function buildUntrackedParsedDiff(textContent: string, language = ''): ParsedUnifiedDiff {
  const normalized = textContent.replace(/\r\n/g, '\n');
  const rawLines = normalized.split('\n');
  if (rawLines.length > 1 && rawLines[rawLines.length - 1] === '') {
    rawLines.pop();
  }
  const lines: ParsedDiffLine[] = rawLines.map((content, index) => ({
    type: 'add',
    content,
    oldLine: null,
    newLine: index + 1,
  }));
  const hunk: ParsedDiffHunk = {
    id: 'hunk-untracked',
    header: `@@ -0,0 +1,${lines.length} @@`,
    contextHeading: '',
    oldStart: 0,
    oldCount: 0,
    newStart: 1,
    newCount: lines.length,
    lines,
    splitRows: [],
  };
  hunk.splitRows = buildSplitRowsAndInlineDiffs(hunk.id, hunk.lines, language);
  return {
    hunks: [hunk],
    additions: lines.length,
    deletions: 0,
    isBinary: false,
  };
}
