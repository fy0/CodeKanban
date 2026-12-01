import { describe, expect, it } from 'vitest';
import {
  buildUntrackedParsedDiff,
  computeInlineLineDiff,
  parseUnifiedDiff,
} from '@/components/files/unifiedDiffParser';

describe('unifiedDiffParser', () => {
  it('parses hunks, dual line numbers, additions, deletions, and split pairs', () => {
    const raw = [
      'diff --git a/app.ts b/app.ts',
      '--- a/app.ts',
      '+++ b/app.ts',
      '@@ -10,4 +10,5 @@ function greet() {',
      ' const greeting = "hello";',
      '-console.log(greeting);',
      '+console.log(greeting.toUpperCase());',
      '+return greeting;',
      ' }',
    ].join('\n');

    const parsed = parseUnifiedDiff(raw, 'typescript');
    expect(parsed.isBinary).toBe(false);
    expect(parsed.additions).toBe(2);
    expect(parsed.deletions).toBe(1);
    expect(parsed.hunks).toHaveLength(1);

    const hunk = parsed.hunks[0]!;
    expect(hunk.contextHeading).toBe('function greet() {');
    expect(hunk.lines.map(line => [line.type, line.oldLine, line.newLine])).toEqual([
      ['context', 10, 10],
      ['del', 11, null],
      ['add', null, 11],
      ['add', null, 12],
      ['context', 12, 13],
    ]);

    // Split view pairs the deleted line with the first added line and leaves the second unpaired.
    expect(hunk.splitRows).toHaveLength(4);
    expect(hunk.splitRows[1]!.left?.oldLine).toBe(11);
    expect(hunk.splitRows[1]!.right?.newLine).toBe(11);
    expect(hunk.splitRows[2]!.left).toBeNull();
    expect(hunk.splitRows[2]!.right?.newLine).toBe(12);
    expect(hunk.splitRows[1]!.right?.highlightedHtml).toContain('diff-inline-mark');
  });

  it('computes inline character diff segments for modified lines', () => {
    const inline = computeInlineLineDiff('const port = 3000;', 'const port = 8080;');
    expect(inline).not.toBeNull();
    expect(inline!.oldSegments.find(seg => seg.changed)?.text).toBe('3000');
    expect(inline!.newSegments.find(seg => seg.changed)?.text).toBe('8080');
  });

  it('synthesizes a pure-addition diff for untracked text files', () => {
    const parsed = buildUntrackedParsedDiff('line one\nline two\n', 'text');
    expect(parsed.additions).toBe(2);
    expect(parsed.deletions).toBe(0);
    expect(parsed.hunks[0]!.lines.map(line => [line.type, line.newLine, line.content])).toEqual([
      ['add', 1, 'line one'],
      ['add', 2, 'line two'],
    ]);
  });
});
