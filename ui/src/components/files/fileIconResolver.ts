export type FileVisualCategory =
  | 'folder'
  | 'folder-open'
  | 'symlink'
  | 'typescript'
  | 'javascript'
  | 'vue'
  | 'go'
  | 'python'
  | 'rust'
  | 'markup'
  | 'style'
  | 'config'
  | 'markdown'
  | 'shell'
  | 'sql'
  | 'cfamily'
  | 'image'
  | 'audio'
  | 'video'
  | 'pdf'
  | 'binary'
  | 'text';

export interface FileVisualMeta {
  category: FileVisualCategory;
  language: string;
  languageLabel: string;
  badgeText?: string;
  color: string;
}

const EXACT_NAME_MAP: Record<string, { category: FileVisualCategory; language: string; label: string; color: string }> = {
  dockerfile: { category: 'config', language: 'dockerfile', label: 'Dockerfile', color: '#0ea5e9' },
  makefile: { category: 'shell', language: 'makefile', label: 'Makefile', color: '#f59e0b' },
  '.gitignore': { category: 'config', language: 'ini', label: 'Git Ignore', color: '#f97316' },
  '.env': { category: 'config', language: 'ini', label: 'Env', color: '#eab308' },
  'go.mod': { category: 'go', language: 'go', label: 'Go Mod', color: '#00add8' },
  'go.sum': { category: 'go', language: '', label: 'Go Sum', color: '#00add8' },
};

const EXT_MAP: Record<string, { category: FileVisualCategory; language: string; label: string; color: string }> = {
  ts: { category: 'typescript', language: 'typescript', label: 'TypeScript', color: '#3178c6' },
  mts: { category: 'typescript', language: 'typescript', label: 'TypeScript', color: '#3178c6' },
  cts: { category: 'typescript', language: 'typescript', label: 'TypeScript', color: '#3178c6' },
  tsx: { category: 'typescript', language: 'typescript', label: 'TSX', color: '#3178c6' },
  js: { category: 'javascript', language: 'javascript', label: 'JavaScript', color: '#d97706' },
  mjs: { category: 'javascript', language: 'javascript', label: 'JavaScript', color: '#d97706' },
  cjs: { category: 'javascript', language: 'javascript', label: 'JavaScript', color: '#d97706' },
  jsx: { category: 'javascript', language: 'javascript', label: 'JSX', color: '#d97706' },
  vue: { category: 'vue', language: 'xml', label: 'Vue', color: '#10b981' },
  go: { category: 'go', language: 'go', label: 'Go', color: '#06b6d4' },
  py: { category: 'python', language: 'python', label: 'Python', color: '#3b82f6' },
  rs: { category: 'rust', language: 'rust', label: 'Rust', color: '#ea580c' },
  java: { category: 'cfamily', language: 'java', label: 'Java', color: '#ef4444' },
  c: { category: 'cfamily', language: 'c', label: 'C', color: '#6366f1' },
  h: { category: 'cfamily', language: 'c', label: 'C Header', color: '#6366f1' },
  cpp: { category: 'cfamily', language: 'cpp', label: 'C++', color: '#6366f1' },
  cc: { category: 'cfamily', language: 'cpp', label: 'C++', color: '#6366f1' },
  cxx: { category: 'cfamily', language: 'cpp', label: 'C++', color: '#6366f1' },
  hpp: { category: 'cfamily', language: 'cpp', label: 'C++ Header', color: '#6366f1' },
  hx: { category: 'cfamily', language: 'haxe', label: 'Haxe', color: '#f97316' },
  html: { category: 'markup', language: 'xml', label: 'HTML', color: '#ea580c' },
  htm: { category: 'markup', language: 'xml', label: 'HTML', color: '#ea580c' },
  xml: { category: 'markup', language: 'xml', label: 'XML', color: '#f97316' },
  svg: { category: 'image', language: 'xml', label: 'SVG', color: '#f59e0b' },
  css: { category: 'style', language: 'css', label: 'CSS', color: '#2563eb' },
  scss: { category: 'style', language: 'scss', label: 'SCSS', color: '#ec4899' },
  sass: { category: 'style', language: 'scss', label: 'Sass', color: '#ec4899' },
  json: { category: 'config', language: 'json', label: 'JSON', color: '#ca8a04' },
  jsonc: { category: 'config', language: 'json', label: 'JSONC', color: '#ca8a04' },
  yaml: { category: 'config', language: 'yaml', label: 'YAML', color: '#8b5cf6' },
  yml: { category: 'config', language: 'yaml', label: 'YAML', color: '#8b5cf6' },
  toml: { category: 'config', language: 'ini', label: 'TOML', color: '#8b5cf6' },
  ini: { category: 'config', language: 'ini', label: 'INI', color: '#64748b' },
  conf: { category: 'config', language: 'ini', label: 'Config', color: '#64748b' },
  env: { category: 'config', language: 'ini', label: 'Env', color: '#eab308' },
  md: { category: 'markdown', language: 'markdown', label: 'Markdown', color: '#0284c7' },
  markdown: { category: 'markdown', language: 'markdown', label: 'Markdown', color: '#0284c7' },
  sh: { category: 'shell', language: 'bash', label: 'Shell', color: '#16a34a' },
  bash: { category: 'shell', language: 'bash', label: 'Bash', color: '#16a34a' },
  zsh: { category: 'shell', language: 'bash', label: 'Zsh', color: '#16a34a' },
  ps1: { category: 'shell', language: 'bash', label: 'PowerShell', color: '#2563eb' },
  sql: { category: 'sql', language: 'sql', label: 'SQL', color: '#db2777' },
  diff: { category: 'text', language: 'diff', label: 'Diff', color: '#64748b' },
  patch: { category: 'text', language: 'diff', label: 'Patch', color: '#64748b' },
};

export function extractFileExtension(fileNameOrPath: string): string {
  const base = fileNameOrPath.split('/').pop() ?? fileNameOrPath;
  const dotIndex = base.lastIndexOf('.');
  if (dotIndex <= 0 || dotIndex === base.length - 1) {
    return '';
  }
  return base.slice(dotIndex + 1).toLowerCase();
}

export function isHtmlFile(path: string): boolean {
  const extension = extractFileExtension(path);
  return extension === 'html' || extension === 'htm';
}

export function resolveFileVisualMeta(
  fileNameOrPath: string,
  options?: { kind?: 'file' | 'directory' | 'symlink'; previewKind?: string; expanded?: boolean }
): FileVisualMeta {
  if (options?.kind === 'directory') {
    return {
      category: options.expanded ? 'folder-open' : 'folder',
      language: '',
      languageLabel: 'Folder',
      color: 'var(--app-warning, #d97706)',
    };
  }
  if (options?.kind === 'symlink') {
    return {
      category: 'symlink',
      language: '',
      languageLabel: 'Symlink',
      color: 'var(--app-info, #0284c7)',
    };
  }

  const base = (fileNameOrPath.split('/').pop() ?? fileNameOrPath).toLowerCase();
  const exact = EXACT_NAME_MAP[base];
  if (exact) {
    return {
      category: exact.category,
      language: exact.language,
      languageLabel: exact.label,
      color: exact.color,
    };
  }
  if (base.startsWith('.env.')) {
    return {
      category: 'config',
      language: 'ini',
      languageLabel: 'Env',
      color: '#eab308',
    };
  }

  const ext = extractFileExtension(base);
  const mapped = EXT_MAP[ext];
  if (mapped) {
    return {
      category: mapped.category,
      language: mapped.language,
      languageLabel: mapped.label,
      color: mapped.color,
    };
  }

  switch (options?.previewKind) {
    case 'image':
      return { category: 'image', language: '', languageLabel: 'Image', color: '#a855f7' };
    case 'audio':
      return { category: 'audio', language: '', languageLabel: 'Audio', color: '#ec4899' };
    case 'video':
      return { category: 'video', language: '', languageLabel: 'Video', color: '#f43f5e' };
    case 'pdf':
      return { category: 'pdf', language: '', languageLabel: 'PDF', color: '#dc2626' };
    case 'markdown':
      return { category: 'markdown', language: 'markdown', languageLabel: 'Markdown', color: '#0284c7' };
    case 'binary':
      return { category: 'binary', language: '', languageLabel: 'Binary', color: 'var(--app-text-muted)' };
    default:
      return {
        category: 'text',
        language: '',
        languageLabel: ext ? ext.toUpperCase() : 'Text',
        color: 'var(--app-text-secondary)',
      };
  }
}

export function resolveHighlightLanguageForPath(fileNameOrPath: string): string {
  return resolveFileVisualMeta(fileNameOrPath).language;
}
