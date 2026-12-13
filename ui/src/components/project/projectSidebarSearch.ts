import type { Project } from '@/types/models';

export interface HighlightSegment {
  text: string;
  match: boolean;
}

function getTimestamp(value: string | null | undefined): number {
  if (!value) {
    return 0;
  }
  const parsed = new Date(value).getTime();
  return Number.isFinite(parsed) ? parsed : 0;
}

function scoreProjectMatch(project: Project, query: string): number {
  const name = project.name.toLocaleLowerCase();
  const path = project.path.toLocaleLowerCase();
  const description = (project.description ?? '').toLocaleLowerCase();

  if (name === query) return 500;
  if (name.startsWith(query)) return 400;
  if (name.includes(query)) return 300;
  if (path.includes(query)) return 200;
  if (description.includes(query)) return 100;
  return 0;
}

/**
 * Filter and rank all projects for the inline top-left sidebar quick-open search.
 * Matches project name, path, and description, prioritizing closer name matches,
 * then pinned priority, then recent access time.
 */
export function filterProjectsForQuickSearch(
  projects: readonly Project[],
  rawQuery: string
): Project[] {
  const query = rawQuery.trim().toLocaleLowerCase();
  if (!query) {
    return [...projects];
  }

  const scored: Array<{ project: Project; score: number }> = [];
  for (const project of projects) {
    const score = scoreProjectMatch(project, query);
    if (score > 0) {
      scored.push({ project, score });
    }
  }

  scored.sort((a, b) => {
    if (a.score !== b.score) {
      return b.score - a.score;
    }
    const priorityA = a.project.priority ?? 0;
    const priorityB = b.project.priority ?? 0;
    if (priorityA !== priorityB) {
      return priorityB - priorityA;
    }
    const accessDiff =
      getTimestamp(b.project.lastAccessedAt) - getTimestamp(a.project.lastAccessedAt);
    if (accessDiff !== 0) {
      return accessDiff;
    }
    return a.project.name.localeCompare(b.project.name);
  });

  return scored.map(entry => entry.project);
}

/**
 * Split text into safe plain-text segments for search highlighting without raw HTML injection.
 */
export function splitHighlightSegments(
  text: string | null | undefined,
  rawQuery: string
): HighlightSegment[] {
  const source = text ?? '';
  if (!source) {
    return [];
  }
  const query = rawQuery.trim();
  if (!query) {
    return [{ text: source, match: false }];
  }

  const lowerSource = source.toLocaleLowerCase();
  const lowerQuery = query.toLocaleLowerCase();
  const segments: HighlightSegment[] = [];

  if (lowerSource.length === source.length && lowerQuery.length === query.length) {
    let cursor = 0;
    while (cursor < source.length) {
      const foundAt = lowerSource.indexOf(lowerQuery, cursor);
      if (foundAt === -1) {
        segments.push({ text: source.slice(cursor), match: false });
        break;
      }
      if (foundAt > cursor) {
        segments.push({ text: source.slice(cursor, foundAt), match: false });
      }
      segments.push({
        text: source.slice(foundAt, foundAt + lowerQuery.length),
        match: true,
      });
      cursor = foundAt + lowerQuery.length;
    }
    return segments;
  }

  // Fallback when locale case folding changes string lengths (e.g. 'İ' -> 'i\u0307'):
  // map each folded code unit back to its original UTF-16 index range in `source`.
  const foldedChars: string[] = [];
  const originStart: number[] = [];
  const originEnd: number[] = [];
  for (let index = 0; index < source.length; ) {
    const codePoint = source.codePointAt(index)!;
    const step = codePoint > 0xffff ? 2 : 1;
    const folded = source.slice(index, index + step).toLocaleLowerCase();
    for (let offset = 0; offset < folded.length; offset += 1) {
      foldedChars.push(folded[offset]!);
      originStart.push(index);
      originEnd.push(index + step);
    }
    index += step;
  }
  const foldedSource = foldedChars.join('');
  let foldedCursor = 0;
  let sourceCursor = 0;

  while (foldedCursor < foldedSource.length) {
    const foundAt = foldedSource.indexOf(lowerQuery, foldedCursor);
    if (foundAt === -1) {
      break;
    }
    const matchStart = originStart[foundAt]!;
    const matchEnd = originEnd[foundAt + lowerQuery.length - 1]!;
    if (matchStart < sourceCursor) {
      foldedCursor = foundAt + 1;
      continue;
    }
    if (matchStart > sourceCursor) {
      segments.push({ text: source.slice(sourceCursor, matchStart), match: false });
    }
    segments.push({ text: source.slice(matchStart, matchEnd), match: true });
    sourceCursor = matchEnd;
    foldedCursor = foundAt + lowerQuery.length;
  }
  if (sourceCursor < source.length) {
    segments.push({ text: source.slice(sourceCursor), match: false });
  }

  return segments;
}
