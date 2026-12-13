import { describe, expect, it } from 'vitest';
import { buildProjectBadgeMap } from '@/utils/projectBadge';
import { projectIconKind, resolveSidebarInitials } from '../projectSidebarIcon';

describe('sidebar project icons', () => {
  it.each([
    ['veriflow', 'VW'],
    ['codekanban', 'CN'],
    ['codes', 'CS'],
    ['sealdice-core', 'SC'],
    ['go-template-gorm', 'GG'],
    ['  .Recent Alpha  ', 'RA'],
    ['bluge', 'BE'],
    ['X', 'X'],
    ['xr', 'XR'],
    ['项目后端', '项'],
    ['【运维】', '运'],
    ['', '?'],
  ])('abbreviates %s as %s', (name, initials) => {
    expect(resolveSidebarInitials(name)).toBe(initials);
  });

  it('does not change other project badges or color assignments', () => {
    const name = () => 'codekanban';
    const normal = buildProjectBadgeMap(['p'], name).get('p');
    const sidebar = buildProjectBadgeMap(['p'], name, resolveSidebarInitials).get('p');
    expect(normal?.label).toBe('C');
    expect(sidebar).toEqual({ label: 'CN', color: normal?.color });
  });

  it.each([
    ['', 'auto'],
    ['A', 'single'],
    ['项', 'single'],
    ['运维', 'invalid'],
    ['中A', 'invalid'],
    ['V2', 'pair'],
    ['WW', 'pair'],
    ['👩🏽‍💻', 'emoji'],
    ['🏳️‍🌈', 'emoji'],
    ['🛠️', 'emoji'],
    ['data:image/png;base64,AAAA', 'image'],
    ['https://example.com/image.png', 'invalid'],
    ['abc', 'invalid'],
    ['a b', 'invalid'],
    ['🐳🦊', 'invalid'],
  ])('renders %s as %s', (text, kind) => {
    expect(projectIconKind(text)).toBe(kind);
  });
});
