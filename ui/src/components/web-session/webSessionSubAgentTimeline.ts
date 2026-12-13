import type { WebSessionBlock, WebSessionSubAgent } from '@/stores/webSession';

import { normalizeWebSessionActivityToolKind } from '@/constants/webSessionActivityDisplayMode';
import {
  isSubAgentActivityBlock,
  isSubAgentNotice,
  subAgentActivitySummary,
} from './webSessionSubAgentActivity';

// A failed delegation may have no child thread to show the error in.
export function belongsToMainTimeline(
  block: WebSessionBlock,
  child: WebSessionSubAgent | null,
  hasAgents: boolean
) {
  if (child || isSubAgentNotice(block)) return false;
  const kind = block.tool?.kind || String(block.tool?.meta?.kind || block.itemType);
  return (
    !hasAgents ||
    block.tool?.status === 'error' ||
    normalizeWebSessionActivityToolKind(kind) !== 'sub_agent_tool_call'
  );
}

export function mergeSubAgentHistory(
  id: string,
  history: readonly WebSessionBlock[],
  live: readonly WebSessionBlock[]
) {
  const byId = new Map<string, WebSessionBlock>();
  const prompts = new Set<string>();
  const assignments: WebSessionBlock[] = [];
  for (const rows of [history, live]) {
    for (const row of rows) {
      if (row.sourceThreadId?.trim() !== id) {
        const assignment = delegatedTask(row, id);
        if (assignment) assignments.push(assignment);
        continue;
      }
      if (!isSubAgentActivityBlock(row)) continue;
      if (row.kind === 'user') prompts.add(row.text.trim());
      byId.set(row.id || row.key, row);
    }
  }
  for (const assignment of assignments) {
    if (!prompts.has(assignment.text)) byId.set(assignment.id, assignment);
  }
  return [...byId.values()].sort(
    (a, b) => a.orderIndex - b.orderIndex || a.timestamp - b.timestamp
  );
}

// Codex can send the prompt only on the parent's collaboration call. Show it
// as a task when we have the call but no corresponding child user message.
function delegatedTask(row: WebSessionBlock, threadId: string): WebSessionBlock | undefined {
  const tool = row.tool;
  if (
    !tool ||
    tool.status === 'error' ||
    normalizeWebSessionActivityToolKind(tool.kind) !== 'sub_agent_tool_call'
  )
    return;
  const input = tool.input as Record<string, unknown> | undefined;
  const receivers = input?.receiverThreadIds;
  if (!Array.isArray(receivers) || !receivers.includes(threadId)) return;
  const text = typeof input?.prompt === 'string' ? input.prompt.trim() : '';
  if (!text) return;
  const key = 'assignment:' + row.key;
  return {
    id: key,
    key,
    kind: 'user',
    itemType: 'user_message',
    sourceThreadId: threadId,
    text,
    orderIndex: row.orderIndex,
    timestamp: row.timestamp,
    attachments: [],
  };
}

export function subAgentActivityPreviews(
  blocks: readonly WebSessionBlock[],
  threadIds: string[],
  showReasoning: boolean
) {
  const latest = new Map<string, string>();
  const ids = new Set(threadIds);
  for (let i = blocks.length - 1; i >= 0 && latest.size < ids.size; i--) {
    const block = blocks[i]!;
    const id = block.sourceThreadId?.trim();
    if (!id || !ids.has(id) || latest.has(id) || !isSubAgentActivityBlock(block)) continue;
    if (block.tool?.kind === 'reasoning' && !showReasoning) continue;
    const text = subAgentActivitySummary(block);
    if (text) latest.set(id, block.tool ? subAgentCommandPreview(text) : text);
  }
  return latest;
}

// Unwrap common shell launchers for one-line previews only. The original
// command remains intact in the tooltip, search index and detail dialog.
export function subAgentCommandPreview(command: string) {
  const text = command.trim();
  const match = /^(?:"([^"]+)"|'([^']+)'|(\S+))\s+([\s\S]+)$/.exec(text);
  if (!match) return text;
  const shell = (match[1] || match[2] || match[3] || '').split(/[\\/]/).pop()?.toLowerCase();
  const args = match[4] || '';
  let body = args;
  if (/^(?:powershell|pwsh)(?:\.exe)?$/.test(shell || '')) {
    body = args.replace(/^(?:-(?:noprofile|nologo|noninteractive)\s+)*-(?:command|c)\s+/i, '');
  } else if (shell === 'bash' || shell === 'sh' || shell === 'zsh') {
    body = args.replace(/^-l?c\s+/, '');
  } else if (shell === 'cmd.exe' || shell === 'cmd') {
    body = args.replace(/^\/c\s+/i, '');
  }
  if (!body || body === args) return text;
  const quote = body[0];
  const unquoted =
    (quote === '"' || quote === "'") && body.endsWith(quote)
      ? body.slice(1, -1).trim() || text
      : body;
  return (
    unquoted.replace(
      /^\[Console\]::OutputEncoding\s*=\s*\[Text\.UTF8Encoding\]::new\(\$false\);\s*/i,
      ''
    ) || unquoted
  );
}
