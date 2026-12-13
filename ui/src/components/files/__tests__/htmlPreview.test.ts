// @vitest-environment happy-dom

import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import FilePreviewSurface from '@/components/files/FilePreviewSurface.vue';
import WebSessionLocalFileDialog from '@/components/web-session/WebSessionLocalFileDialog.vue';
import type { FileManagerPreviewResult } from '@/types/fileManager';

vi.mock('@/composables/useLocale', () => ({
  useLocale: () => ({ t: (key: string) => key }),
}));

function htmlFile(name: string): FileManagerPreviewResult {
  return {
    entry: {
      name,
      path: name,
      kind: 'file',
      previewKind: 'text',
      size: 0,
      modifiedAt: '',
      hidden: false,
    },
    previewKind: 'text',
    textContent: '<main\n class="demo">Hello</main>\n<script>const n = 1;</script>',
    truncated: false,
    inlineUrl: `/api/v1/projects/p/files/site/project:p/${name}`,
    downloadUrl: '',
  };
}

describe('HTML files', () => {
  it('offers a browser action only for HTML files', async () => {
    const wrapper = mount(WebSessionLocalFileDialog, {
      props: { show: true, action: '', target: { name: 'readme.md', path: 'readme.md' } },
      global: {
        stubs: {
          NModal: { template: '<div><slot name="footer" /></div>' },
          NButton: { template: '<button><slot /></button>' },
        },
      },
    });
    expect(wrapper.text()).not.toContain('localFileOpenBrowser');
    await wrapper.setProps({ target: { name: 'INDEX.HTM', path: 'INDEX.HTM' } });
    const button = wrapper.findAll('button').find(b => b.text().includes('localFileOpenBrowser'));
    await button!.trigger('click');
    expect(wrapper.emitted('open-browser')).toHaveLength(1);
    wrapper.unmount();
  });

  it('starts with highlighted source, isolates rendered HTML and resets on file changes', async () => {
    const previewResult = htmlFile('index.html');
    const wrapper = mount(FilePreviewSurface, {
      props: {
        previewResult,
        previewMode: 'file',
        renderedMarkdown: '',
        previewLoading: false,
        previewError: '',
        previewFallbackText: '',
        previewMeta: '',
        emptyLabel: '',
        binaryPreviewHint: '',
        previewTruncatedLabel: '',
        downloadLabel: '',
        showDiffToggle: false,
        fileLabel: '',
        diffLabel: '',
        diffResult: null,
        diffLoading: false,
        diffError: '',
        diffUnavailableText: '',
      },
    });
    expect(wrapper.find('iframe').exists()).toBe(false);
    expect(wrapper.get('.hljs .hljs-name').text()).toBe('main');
    expect(wrapper.get('.hljs .hljs-attr').text()).toBe('class');
    expect(wrapper.get('.hljs .hljs-string').text()).toBe('"demo"');
    expect(wrapper.get('.hljs .hljs-keyword').text()).toBe('const');
    const [preview, source] = wrapper.findAll('.preview-seg-btn');
    await preview!.trigger('click');
    expect(wrapper.get('iframe').attributes('sandbox')).toBe('allow-scripts');
    expect(wrapper.get('iframe').attributes('src')).toBe(previewResult.inlineUrl);
    expect(wrapper.find('.code-viewer').exists()).toBe(false);
    await source!.trigger('click');
    expect(wrapper.find('iframe').exists()).toBe(false);
    await preview!.trigger('click');
    await wrapper.setProps({ previewResult: htmlFile('another.HTM') });
    expect(wrapper.find('.code-viewer').exists()).toBe(true);
    expect(wrapper.find('iframe').exists()).toBe(false);
    wrapper.unmount();
  });
});
