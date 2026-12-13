import { describe, expect, it } from 'vitest';
import type { Project } from '@/types/models';
import {
  filterProjectsForQuickSearch,
  splitHighlightSegments,
} from '@/components/project/projectSidebarSearch';

function makeProject(overrides: Partial<Project> & Pick<Project, 'id' | 'name' | 'path'>): Project {
  return {
    description: '',
    defaultBranch: 'main',
    worktreeBasePath: '',
    remoteUrl: '',
    hidePath: false,
    priority: null,
    lastAccessedAt: null,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

describe('projectSidebarSearch', () => {
  const projects = [
    makeProject({
      id: 'p1',
      name: 'Backend API',
      path: '/work/codekanban-api',
      description: 'Go server',
      lastAccessedAt: '2026-06-01T10:00:00Z',
    }),
    makeProject({
      id: 'p2',
      name: 'CodeKanban',
      path: '/work/main',
      description: 'Workspace app',
      priority: 5,
      lastAccessedAt: '2026-05-01T10:00:00Z',
    }),
    makeProject({
      id: 'p3',
      name: 'My CodeKanban Plugin',
      path: '/work/plugin',
      description: 'Extension',
      lastAccessedAt: '2026-07-01T10:00:00Z',
    }),
    makeProject({
      id: 'p4',
      name: 'Docs',
      path: '/work/docs',
      description: 'CodeKanban documentation',
    }),
  ];

  it('ranks exact and prefix name matches above substring, path, and description matches', () => {
    const results = filterProjectsForQuickSearch(projects, 'codekanban');
    expect(results.map(p => p.id)).toEqual(['p2', 'p3', 'p1', 'p4']);
  });

  it('matches non-recent projects seamlessly without requiring recent access timestamps', () => {
    const results = filterProjectsForQuickSearch(projects, 'documentation');
    expect(results.map(p => p.id)).toEqual(['p4']);
  });

  it('splits highlight segments safely across repeated case-insensitive occurrences', () => {
    expect(splitHighlightSegments('CodeKanban code', 'code')).toEqual([
      { text: 'Code', match: true },
      { text: 'Kanban ', match: false },
      { text: 'code', match: true },
    ]);
    expect(splitHighlightSegments('Alpha', '')).toEqual([{ text: 'Alpha', match: false }]);
    expect(splitHighlightSegments('İstanbul api', 'api')).toEqual([
      { text: 'İstanbul ', match: false },
      { text: 'api', match: true },
    ]);
  });
});
