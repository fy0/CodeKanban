import type { FileManagerChangeEntry } from '@/types/fileManager';

export type GitChangeSectionKey = 'staged' | 'unstaged';

export interface GitChangeRowItem {
  key: string;
  section: GitChangeSectionKey;
  entry: FileManagerChangeEntry;
  fileName: string;
  dirPath: string;
}

export interface GitChangeTreeNode {
  key: string;
  kind: 'folder' | 'file';
  label: string;
  path: string;
  depth: number;
  section: GitChangeSectionKey;
  children?: GitChangeTreeNode[];
  item?: GitChangeRowItem;
  fileCount: number;
}

export function splitChangeEntryPath(path: string): { fileName: string; dirPath: string } {
  const normalized = path.replace(/\\/g, '/');
  const slashIndex = normalized.lastIndexOf('/');
  if (slashIndex < 0) {
    return { fileName: normalized, dirPath: '' };
  }
  return {
    fileName: normalized.slice(slashIndex + 1),
    dirPath: normalized.slice(0, slashIndex),
  };
}

export function partitionGitChanges(entries: FileManagerChangeEntry[]): {
  staged: GitChangeRowItem[];
  unstaged: GitChangeRowItem[];
  hasStageMetadata: boolean;
} {
  const staged: GitChangeRowItem[] = [];
  const unstaged: GitChangeRowItem[] = [];
  let hasStageMetadata = false;

  for (const entry of entries) {
    const { fileName, dirPath } = splitChangeEntryPath(entry.path);
    const isStaged = entry.status.staged === true;
    const isUnstaged = entry.status.unstaged === true;
    if (isStaged || isUnstaged) {
      hasStageMetadata = true;
    }

    if (isStaged) {
      staged.push({
        key: `staged:${entry.path}`,
        section: 'staged',
        entry,
        fileName,
        dirPath,
      });
    }
    if (isUnstaged || !isStaged) {
      unstaged.push({
        key: `unstaged:${entry.path}`,
        section: 'unstaged',
        entry,
        fileName,
        dirPath,
      });
    }
  }

  return { staged, unstaged, hasStageMetadata };
}

interface MutableFolderNode {
  name: string;
  path: string;
  folders: Map<string, MutableFolderNode>;
  files: GitChangeRowItem[];
}

function finalizeTreeNodes(
  folder: MutableFolderNode,
  section: GitChangeSectionKey,
  depth: number
): GitChangeTreeNode[] {
  const result: GitChangeTreeNode[] = [];

  const sortedFolders = Array.from(folder.folders.values()).sort((a, b) =>
    a.name.localeCompare(b.name)
  );
  for (const childFolder of sortedFolders) {
    // Compress single-child folder chains (like GitHub PR / VS Code compact folders).
    let compactLabel = childFolder.name;
    let compactNode = childFolder;
    while (compactNode.files.length === 0 && compactNode.folders.size === 1) {
      const next = compactNode.folders.values().next().value!;
      compactLabel = `${compactLabel}/${next.name}`;
      compactNode = next;
    }
    const children = finalizeTreeNodes(compactNode, section, depth + 1);
    const fileCount = children.reduce((sum, node) => sum + node.fileCount, 0);
    result.push({
      key: `${section}:dir:${compactNode.path}`,
      kind: 'folder',
      label: compactLabel,
      path: compactNode.path,
      depth,
      section,
      children,
      fileCount,
    });
  }

  const sortedFiles = [...folder.files].sort((a, b) => a.fileName.localeCompare(b.fileName));
  for (const item of sortedFiles) {
    result.push({
      key: item.key,
      kind: 'file',
      label: item.fileName,
      path: item.entry.path,
      depth,
      section,
      item,
      fileCount: 1,
    });
  }

  return result;
}

export function buildGitChangesTree(
  items: GitChangeRowItem[],
  section: GitChangeSectionKey
): GitChangeTreeNode[] {
  const root: MutableFolderNode = {
    name: '',
    path: '',
    folders: new Map(),
    files: [],
  };

  for (const item of items) {
    const parts = item.entry.path.split('/').filter(Boolean);
    if (parts.length <= 1) {
      root.files.push(item);
      continue;
    }
    let cursor = root;
    let currentPath = '';
    for (let i = 0; i < parts.length - 1; i += 1) {
      const part = parts[i]!;
      currentPath = currentPath ? `${currentPath}/${part}` : part;
      let next = cursor.folders.get(part);
      if (!next) {
        next = { name: part, path: currentPath, folders: new Map(), files: [] };
        cursor.folders.set(part, next);
      }
      cursor = next;
    }
    cursor.files.push(item);
  }

  return finalizeTreeNodes(root, section, 0);
}

export function flattenGitChangesTree(
  nodes: GitChangeTreeNode[],
  collapsedDirs: Set<string>
): GitChangeTreeNode[] {
  const out: GitChangeTreeNode[] = [];
  const walk = (list: GitChangeTreeNode[]) => {
    for (const node of list) {
      out.push(node);
      if (node.kind === 'folder' && node.children?.length && !collapsedDirs.has(node.key)) {
        walk(node.children);
      }
    }
  };
  walk(nodes);
  return out;
}
