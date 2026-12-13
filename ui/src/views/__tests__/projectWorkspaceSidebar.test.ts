import { describe, expect, it } from 'vitest';

import {
  PROJECT_SIDEBAR_DEFAULT_WIDTH,
  PROJECT_SIDEBAR_MIN_WIDTH,
  PROJECT_SIDEBAR_MAX_WIDTH,
  MIN_MAIN_WORKSPACE_WIDTH,
  WORKTREE_SIDEBAR_DEFAULT_WIDTH,
  WORKTREE_SIDEBAR_MAX_WIDTH,
  WORKTREE_SIDEBAR_MIN_WIDTH,
  clampProjectSidebarWidth,
  migrateProjectSidebarWidth,
  normalizeWorktreeSidebarWidth,
  resolveProjectSidebarDragWidth,
  resolveProjectSidebarMaxWidth,
} from '@/views/projectWorkspaceSidebar';

describe('projectWorkspaceSidebar', () => {
  it('clamps widths within the supported range', () => {
    expect(clampProjectSidebarWidth(PROJECT_SIDEBAR_MIN_WIDTH, 80, 340)).toBe(144);
    expect(clampProjectSidebarWidth(PROJECT_SIDEBAR_MIN_WIDTH, 280, 340)).toBe(280);
    expect(clampProjectSidebarWidth(PROJECT_SIDEBAR_MIN_WIDTH, 420, 340)).toBe(340);
  });

  it('computes the max width from viewport and worktree visibility', () => {
    expect(
      resolveProjectSidebarMaxWidth({
        windowWidth: WORKTREE_SIDEBAR_DEFAULT_WIDTH + MIN_MAIN_WORKSPACE_WIDTH + 280,
        worktreeCollapsed: false,
        worktreeWidth: WORKTREE_SIDEBAR_DEFAULT_WIDTH,
      })
    ).toBe(280);

    expect(
      resolveProjectSidebarMaxWidth({
        windowWidth: 1400,
        worktreeCollapsed: true,
        worktreeWidth: WORKTREE_SIDEBAR_MAX_WIDTH,
      })
    ).toBe(PROJECT_SIDEBAR_MAX_WIDTH);
  });

  it('reserves the current Worktree sidebar width', () => {
    const windowWidth = 850;

    expect(
      resolveProjectSidebarMaxWidth({
        windowWidth,
        worktreeCollapsed: false,
        worktreeWidth: WORKTREE_SIDEBAR_MIN_WIDTH,
      })
    ).toBe(290);
    expect(
      resolveProjectSidebarMaxWidth({
        windowWidth,
        worktreeCollapsed: false,
        worktreeWidth: WORKTREE_SIDEBAR_MAX_WIDTH,
      })
    ).toBe(210);
  });

  it('normalizes persisted Worktree sidebar widths', () => {
    expect(normalizeWorktreeSidebarWidth(undefined)).toBe(WORKTREE_SIDEBAR_DEFAULT_WIDTH);
    expect(normalizeWorktreeSidebarWidth(Number.NaN)).toBe(WORKTREE_SIDEBAR_DEFAULT_WIDTH);
    expect(normalizeWorktreeSidebarWidth(220)).toBe(WORKTREE_SIDEBAR_MIN_WIDTH);
    expect(normalizeWorktreeSidebarWidth(281.6)).toBe(282);
    expect(normalizeWorktreeSidebarWidth(360)).toBe(WORKTREE_SIDEBAR_MAX_WIDTH);
  });

  it.each([40, 68, 119, 120, 144])('keeps the project list readable at %ipx', width => {
    expect(resolveProjectSidebarDragWidth(width, 312)).toBe(PROJECT_SIDEBAR_MIN_WIDTH);
  });

  it('adopts the slimmer defaults while preserving custom widths', () => {
    expect(migrateProjectSidebarWidth(null)).toBe(168);
    expect(migrateProjectSidebarWidth('240')).toBe(168);
    expect(migrateProjectSidebarWidth('200')).toBe(144);
    expect(migrateProjectSidebarWidth('68')).toBe(144);
    expect(migrateProjectSidebarWidth('185')).toBe(185);
    expect(migrateProjectSidebarWidth('294')).toBe(294);
  });

  it('falls back to the default for invalid stored widths', () => {
    expect(resolveProjectSidebarDragWidth(Number.NaN, 360)).toBe(PROJECT_SIDEBAR_DEFAULT_WIDTH);
  });

  it('keeps dragged widths continuous up to the available space', () => {
    expect(resolveProjectSidebarDragWidth(145, 360)).toBe(145);
    expect(resolveProjectSidebarDragWidth(200, 360)).toBe(200);
    expect(resolveProjectSidebarDragWidth(240, 360)).toBe(240);
    expect(resolveProjectSidebarDragWidth(268.6, 360)).toBe(269);
    expect(resolveProjectSidebarDragWidth(320, 280)).toBe(280);
  });
});
