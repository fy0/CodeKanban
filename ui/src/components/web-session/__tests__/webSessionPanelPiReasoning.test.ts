import { readFileSync } from 'node:fs';

import { describe, expect, it } from 'vitest';

const panelSource = readFileSync(new URL('../WebSessionPanel.vue', import.meta.url), 'utf8');

describe('WebSessionPanel streaming render cost', () => {
  it('routes Pi thinking through the throttled streaming markdown controller', () => {
    // The streaming surfaces are the only ones allowed to bypass a full
    // re-render per delta; thinking has to be one of them.
    expect(panelSource).toMatch(
      /type StreamingMarkdownSurface = 'message' \| 'plan' \| 'reasoning'/
    );
    expect(panelSource).toMatch(
      /function isStreamingReasoningMarkdownBlock\(block: WebSessionBlock\)/
    );
    expect(panelSource).toMatch(/key: buildStreamingMarkdownKey\(block, 'reasoning'\)/);
    expect(panelSource).toMatch(/getEffectiveStreamingMarkdownText\(block, 'reasoning'\)/);
  });

  it('streams thinking through the block-by-block markdown renderer', () => {
    // Settled blocks keep their HTML across deltas, so streaming bodies render
    // markdown without re-parsing the whole body on every chunk.
    expect(panelSource).toMatch(
      /import WebSessionStreamingMarkdown from '@\/components\/web-session\/WebSessionStreamingMarkdown\.vue';/
    );
    expect(panelSource).toMatch(/:blocks="getReasoningStreamingBlocks\(item\)"/);
    expect(panelSource).toMatch(/:blocks="getMessageStreamingBlocks\(item\)"/);
    expect(panelSource).toMatch(/renderStreamingMarkdownBlocks\(`reasoning:\$\{block\.key\}`/);
    expect(panelSource).toMatch(/:blocks="getReasoningStreamingBlocks\(item\)"\s*\/>/);
    // The settled branch still renders the cached whole-body markdown.
    expect(panelSource).toMatch(/v-html="renderMarkdown\(getReasoningMarkdownText\(item\)\)"/);
    // Neither branch may read the raw output directly any more.
    expect(panelSource).not.toMatch(/renderMarkdown\(item\.tool\.output \|\| ''\)/);
  });

  it('streams plan cards through the same incremental renderer', () => {
    expect(panelSource).toMatch(/v-else-if="isStreamingPlanMarkdownBlock\(item\)"/);
    expect(panelSource).toMatch(/:blocks="getPlanStreamingBlocks\(item\)"/);
    expect(panelSource).toContain('`plan:${block.key}`');
  });

  it('keeps the reasoning preview off a full-body split', () => {
    const previewStart = panelSource.indexOf('function reasoningDisclosurePreview');
    expect(previewStart).toBeGreaterThan(-1);
    const previewBody = panelSource.slice(previewStart, previewStart + 700);

    expect(previewBody).toContain('lastIndexOf(');
    expect(previewBody).not.toContain('.split(');
  });

  it('coalesces pending auto-scroll runs instead of cancelling them', () => {
    expect(panelSource).toMatch(/let timelineScrollSyncScheduled = false;/);
    expect(panelSource).toMatch(/if \(timelineScrollSyncScheduled && !force\) \{\s*return;/);
    expect(panelSource).toMatch(
      /function invalidateTimelineScrollSync\(\) \{\s*timelineScrollSyncVersion \+= 1;\s*timelineScrollSyncScheduled = false;/
    );
  });

  it('strips Magic Context markers from tool output rows', () => {
    expect(panelSource).toMatch(/stripMagicContextTags\(item\.tool\.output\)/);
  });
});
