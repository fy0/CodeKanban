// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { mount, type VueWrapper } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { ref } from 'vue';
import RecentProjects from '../RecentProjects.vue';
import { PROJECT_ICONS_KEY } from '../projectSidebarIcon';
import { useProjectStore } from '@/stores/project';
import { useTerminalStore } from '@/stores/terminal';
import { useWebSessionStore } from '@/stores/webSession';
import type { Project } from '@/types/models';

const pushMock = vi.fn();

vi.mock('vue-router', () => ({
  useRoute: () => ({ name: 'project', params: { id: 'p-recent' }, query: {} }),
  useRouter: () => ({ push: pushMock }),
}));

vi.mock('@/composables/useLocale', () => ({
  useLocale: () => ({
    t: (key: string) => key,
    locale: ref('zh-CN'),
  }),
}));

vi.mock('@/composables/useAppClipboard', () => ({
  useAppClipboard: () => ({ copyText: vi.fn() }),
}));

vi.mock('naive-ui', async importOriginal => {
  const actual = await importOriginal<typeof import('naive-ui')>();
  return {
    ...actual,
    useDialog: () => ({ info: vi.fn(), warning: vi.fn() }),
  };
});

vi.mock('@/api', () => ({
  default: {
    system: { checkUpdate: vi.fn() },
    project: { updatePriority: vi.fn() },
  },
  useReq: () => ({ send: vi.fn().mockResolvedValue(null) }),
}));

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

let wrapper: VueWrapper | null = null;

beforeEach(() => {
  setActivePinia(createPinia());
  pushMock.mockReset();

  const projectStore = useProjectStore();
  projectStore.projects = [
    makeProject({
      id: 'p-recent',
      name: 'Recent Alpha',
      path: '/work/recent-alpha',
      lastAccessedAt: '2026-06-01T10:00:00Z',
    }),
    makeProject({
      id: 'p-hidden',
      name: 'Hidden Phoenix',
      path: '/work/phoenix',
      description: 'Not in recent list',
      lastAccessedAt: null,
    }),
  ];
  vi.spyOn(projectStore, 'recordSessionActivity').mockImplementation(() => {});

  const terminalStore = useTerminalStore();
  vi.spyOn(terminalStore, 'loadTerminalCounts').mockResolvedValue(undefined);
  const webSessionStore = useWebSessionStore();
  vi.spyOn(webSessionStore, 'loadSessionCounts').mockResolvedValue(undefined);
});

afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  localStorage.removeItem(PROJECT_ICONS_KEY);
  vi.restoreAllMocks();
});

function mountSidebar() {
  return mount(RecentProjects, {
    attachTo: document.body,
    props: { currentProjectId: 'p-recent' },
    global: {
      stubs: {
        NScrollbar: { template: '<div><slot /></div>' },
        NPopover: { template: '<div><slot name="trigger" /></div>' },
        NTooltip: { template: '<div><slot name="trigger" /></div>' },
        NIcon: { template: '<span><slot /></span>' },
        NText: { template: '<span><slot /></span>' },
        NTag: { template: '<span><slot /></span>' },
        NButton: { template: '<button><slot /></button>' },
        NDropdown: true,
        NModal: true,
        NAlert: true,
        NSpace: { template: '<div><slot /></div>' },
        ProjectAiStatusSummaryCard: true,
        ProjectCreateDialog: true,
      },
    },
  });
}

describe('RecentProjects sidebar', () => {
  it('shows project initials and omits hidden paths and session counts', async () => {
    const projectStore = useProjectStore();
    projectStore.projects[1]!.name = '凤凰项目';
    projectStore.projects[1]!.hidePath = true;
    projectStore.projects[1]!.priority = 4;
    useTerminalStore().terminalCounts.set('p-recent', 17);
    useWebSessionStore().sessionCounts.set('p-recent', 29);

    wrapper = mountSidebar();
    await wrapper.get('.projects-list-toggle-btn').trigger('click');

    const current = wrapper.get('.project-item[aria-current="page"]');
    const title = current.get('.project-name-row');
    expect(title.get('.project-initial').text()).toBe('RA');
    expect(title.get('.project-initial').attributes('data-kind')).toBe('pair');
    expect(title.get('.project-name').text()).toBe('Recent Alpha');
    expect(current.get('.project-name-row + .project-path').text()).toBe('/work/recent-alpha');
    expect(current.text()).not.toMatch(/17|29/);
    expect(useWebSessionStore().loadSessionCounts).not.toHaveBeenCalled();

    const pinned = wrapper.get('.project-item.is-pinned');
    expect(pinned.get('.project-name-row .project-initial').text()).toBe('凤');
    expect(pinned.get('.project-initial').attributes('data-kind')).toBe('single');
    expect(pinned.get('.project-name').text()).toBe('凤凰项目');
    expect(pinned.html()).not.toContain('/work/phoenix');
    await wrapper.get('.project-unpin').trigger('click');
    expect(pushMock).not.toHaveBeenCalled();
    await pinned.trigger('click');
    expect(pushMock).toHaveBeenCalledWith({ name: 'project', params: { id: 'p-hidden' } });
    expect(projectStore.recordSessionActivity).not.toHaveBeenCalled();
  });

  it('searches across all projects inline and opens a non-recent project directly on Enter', async () => {
    wrapper = mountSidebar();

    // Initially only the recent project is listed; no Back-to-list button in top-left.
    expect(wrapper.text()).toContain('Recent Alpha');
    expect(wrapper.text()).not.toContain('Hidden Phoenix');
    expect(wrapper.text()).not.toContain('common.backToList');

    // Typing in the top-left search input immediately finds non-recent projects.
    const input = wrapper.get('input.project-search-input');
    await input.setValue('Phoenix');
    expect(wrapper.text()).toContain('Hidden Phoenix');
    expect(wrapper.get('.project-initial').text()).toBe('HP');

    // Pressing Enter opens the matched project directly without switching to a projects page.
    await input.trigger('keydown', { key: 'Enter' });
    expect(pushMock).toHaveBeenCalledWith({ name: 'project', params: { id: 'p-hidden' } });
    expect((input.element as HTMLInputElement).value).toBe('');
    await wrapper.setProps({ currentProjectId: 'p-hidden' });
    expect(wrapper.findAll('.project-name').map(item => item.text())).toEqual([
      'Recent Alpha',
      'Hidden Phoenix',
    ]);
    expect(wrapper.get('.project-item.active .project-name').text()).toBe('Hidden Phoenix');
    expect(useProjectStore().recordSessionActivity).not.toHaveBeenCalled();
    expect(useProjectStore().recentProjects.map(project => project.id)).toEqual(['p-recent']);
    await wrapper.setProps({ currentProjectId: 'p-recent' });
    expect(wrapper.text()).not.toContain('Hidden Phoenix');
  });

  it('uses overrides by project ID when filtering, without changing project names', async () => {
    localStorage.setItem(PROJECT_ICONS_KEY, JSON.stringify({ 'p-hidden': '🚀' }));
    wrapper = mountSidebar();
    expect(wrapper.get('.project-initial').text()).toBe('RA');
    await wrapper.get('.project-search-input').setValue('Phoenix');
    expect(wrapper.get('.project-initial').text()).toBe('🚀');
    expect(wrapper.get('.project-name').text()).toBe('Hidden Phoenix');
  });

  it('keeps the selection marker on the active project after switching and reordering', async () => {
    const projects = useProjectStore().projects;
    projects[1]!.lastAccessedAt = '2026-05-01T10:00:00Z';
    wrapper = mountSidebar();
    const markerIndex = () =>
      (wrapper!.get('.projects-list').element as HTMLElement).style.getPropertyValue(
        '--active-project-index'
      );
    expect(markerIndex()).toBe('0');
    await wrapper.setProps({ currentProjectId: 'p-hidden' });
    expect(markerIndex()).toBe('1');
    projects[1]!.lastAccessedAt = '2026-06-02T10:00:00Z';
    await wrapper.vm.$nextTick();
    expect(markerIndex()).toBe('0');
    expect(wrapper.get('.project-item.active .project-name').text()).toBe('Hidden Phoenix');
    await wrapper.get('.project-search-input').setValue('Alpha');
    expect(markerIndex()).toBe('-1');
    expect(wrapper.find('.project-item.active').exists()).toBe(false);
  });

  it('does not intercept Ctrl+K when another editable control is focused', async () => {
    wrapper = mountSidebar();

    const externalInput = document.createElement('input');
    document.body.appendChild(externalInput);
    try {
      externalInput.focus();
      const event = new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, cancelable: true });
      window.dispatchEvent(event);
      expect(event.defaultPrevented).toBe(false);
      expect(document.activeElement).toBe(externalInput);
    } finally {
      externalInput.remove();
    }
  });
});
