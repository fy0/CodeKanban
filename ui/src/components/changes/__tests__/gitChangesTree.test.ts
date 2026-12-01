import { describe, expect, it } from 'vitest';
import {
  buildGitChangesTree,
  flattenGitChangesTree,
  partitionGitChanges,
} from '@/components/changes/gitChangesTree';
import type { FileManagerChangeEntry } from '@/types/fileManager';

function makeEntry(
  path: string,
  opts?: { staged?: boolean; unstaged?: boolean; kind?: FileManagerChangeEntry['status']['kind'] }
): FileManagerChangeEntry {
  return {
    name: path.split('/').pop() ?? path,
    path,
    previewKind: 'text',
    hidden: false,
    exists: true,
    status: {
      kind: opts?.kind ?? 'modified',
      staged: opts?.staged,
      unstaged: opts?.unstaged,
    },
    additions: 3,
    deletions: 1,
    statsAvailable: true,
  };
}

describe('gitChangesTree', () => {
  it('partitions staged, unstaged, and dual-state entries cleanly', () => {
    const result = partitionGitChanges([
      makeEntry('a.ts', { staged: true, unstaged: false }),
      makeEntry('b.ts', { staged: false, unstaged: true }),
      makeEntry('c.ts', { staged: true, unstaged: true }),
    ]);

    expect(result.hasStageMetadata).toBe(true);
    expect(result.staged.map(item => item.entry.path)).toEqual(['a.ts', 'c.ts']);
    expect(result.unstaged.map(item => item.entry.path)).toEqual(['b.ts', 'c.ts']);
  });

  it('compresses single-child folder chains and supports collapsing folders', () => {
    const { unstaged } = partitionGitChanges([
      makeEntry('ui/src/components/files/FileManagerPanel.vue', { unstaged: true }),
      makeEntry('ui/src/components/files/FilePreviewSurface.vue', { unstaged: true }),
      makeEntry('README.md', { unstaged: true }),
    ]);

    const tree = buildGitChangesTree(unstaged, 'unstaged');
    expect(tree).toHaveLength(2);
    expect(tree[0]!.kind).toBe('folder');
    expect(tree[0]!.label).toBe('ui/src/components/files');
    expect(tree[0]!.fileCount).toBe(2);
    expect(tree[1]!.kind).toBe('file');
    expect(tree[1]!.label).toBe('README.md');

    const expanded = flattenGitChangesTree(tree, new Set());
    expect(expanded.map(node => node.label)).toEqual([
      'ui/src/components/files',
      'FileManagerPanel.vue',
      'FilePreviewSurface.vue',
      'README.md',
    ]);

    const collapsed = flattenGitChangesTree(tree, new Set([tree[0]!.key]));
    expect(collapsed.map(node => node.label)).toEqual(['ui/src/components/files', 'README.md']);
  });
});
