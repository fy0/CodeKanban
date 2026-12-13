import type {
  WebSessionApprovalState,
  WebSessionBlock,
  WebSessionHistoryAnswerEntry,
  WebSessionUserInputQuestion,
  WebSessionUserInputState,
} from '@/stores/webSession';

export type WebSessionInteractionKind = 'approval' | 'user_input';
type PendingInteraction = WebSessionApprovalState | WebSessionUserInputState;

export function getWebSessionInteractionKind(
  block: WebSessionBlock
): WebSessionInteractionKind | null {
  if (block.kind !== 'system') return null;
  switch (block.detail?.type) {
    case 'approval_request':
    case 'approval_response':
      return 'approval';
    case 'user_input_request':
    case 'user_input_response':
      return 'user_input';
    default:
      return null;
  }
}

function sourceRequestId(block: WebSessionBlock) {
  return block.sourceItemId?.trim() || String(block.payload?.iid ?? '').trim();
}

export function getWebSessionInteractionRequestId(block: WebSessionBlock) {
  return sourceRequestId(block) || block.id;
}

function interactionKey(kind: WebSessionInteractionKind, requestId: string, timestamp: number) {
  return `interaction:${kind}:${requestId}:${timestamp}`;
}

function matchesApprovalTime(left: number, right: number) {
  // A snapshot can identify the same request at lower precision than the event.
  return Math.floor(left / 1000) === Math.floor(right / 1000);
}

export function hasWebSessionApprovalRow(rows: WebSessionBlock[], fallback: WebSessionBlock) {
  if (fallback.detail?.type !== 'approval_request') return false;
  const id = getWebSessionInteractionRequestId(fallback);
  return rows.some(
    row =>
      row.detail?.type === 'approval_request' &&
      getWebSessionInteractionRequestId(row) === id &&
      matchesApprovalTime(row.timestamp, fallback.timestamp)
  );
}

export function isWebSessionPendingInteraction(
  block: WebSessionBlock,
  kind: WebSessionInteractionKind,
  pending: PendingInteraction | null
) {
  return Boolean(
    pending &&
      !block.interactionEnded &&
      block.detail?.type === `${kind}_request` &&
      (block.id === pending.id ||
        (getWebSessionInteractionRequestId(block) === pending.itemId &&
          (!pending.requestedAt ||
            !block.timestamp ||
            pending.requestedAt === block.timestamp ||
            (kind === 'approval' && matchesApprovalTime(block.timestamp, pending.requestedAt)))))
  );
}

export function prepareWebSessionInteractionRows(blocks: WebSessionBlock[]) {
  return blocks.map(block => {
    const kind = getWebSessionInteractionKind(block);
    return kind && block.detail?.type === `${kind}_request`
      ? {
          ...block,
          key: interactionKey(kind, getWebSessionInteractionRequestId(block), block.timestamp),
        }
      : block;
  });
}

export function withWebSessionPendingInteraction(
  blocks: WebSessionBlock[],
  kind: WebSessionInteractionKind,
  pending: PendingInteraction | null
): WebSessionBlock[] {
  if (!pending || blocks.some(block => isWebSessionPendingInteraction(block, kind, pending)))
    return blocks;
  const key = interactionKey(kind, pending.itemId, pending.requestedAt);
  const detail: NonNullable<WebSessionBlock['detail']> =
    'questions' in pending
      ? { type: 'user_input_request', prompt: pending.prompt, questions: pending.questions }
      : {
          type: 'approval_request',
          prompt: pending.prompt,
          command: pending.command,
          approvalKind: pending.kind,
        };
  const nextIndex = blocks.findIndex(block => block.timestamp > pending.requestedAt);
  const insertionIndex = nextIndex < 0 ? blocks.length : nextIndex;
  const block: WebSessionBlock = {
    key,
    id: pending.id || key,
    sourceItemId: pending.itemId,
    orderIndex: blocks[insertionIndex - 1]?.orderIndex ?? blocks[insertionIndex]?.orderIndex ?? 0,
    timestamp: pending.requestedAt,
    kind: 'system',
    itemType: detail.type,
    text: pending.prompt,
    attachments: [],
    detail,
  };
  return [...blocks.slice(0, insertionIndex), block, ...blocks.slice(insertionIndex)];
}

function sameThread(left: WebSessionBlock, right: WebSessionBlock) {
  return (left.sourceThreadId?.trim() || '') === (right.sourceThreadId?.trim() || '');
}

function matchesRequest(request: WebSessionBlock, response: WebSessionBlock, crossesUser: boolean) {
  if (
    response.timestamp < request.timestamp ||
    getWebSessionInteractionKind(request) !== getWebSessionInteractionKind(response)
  )
    return false;
  const responseId = sourceRequestId(response);
  if (responseId) {
    if (responseId !== getWebSessionInteractionRequestId(request)) return false;
    if (request.sourceThreadId && response.sourceThreadId && !sameThread(request, response))
      return false;
    if (
      request.sourceTurnId &&
      response.sourceTurnId &&
      request.sourceTurnId !== response.sourceTurnId
    )
      return false;
    return (
      !request.runId ||
      !response.runId ||
      request.runId === response.runId ||
      (!response.sourceThreadId && !response.sourceTurnId)
    );
  }
  if (
    crossesUser ||
    response.detail?.type !== 'approval_response' ||
    !sameThread(request, response)
  )
    return false;
  if (request.runId && response.runId && request.runId !== response.runId) return false;
  if (
    request.sourceTurnId &&
    response.sourceTurnId &&
    request.sourceTurnId !== response.sourceTurnId
  )
    return false;
  const prompt = response.detail.prompt?.trim();
  const command = response.detail.command?.trim();
  const requestCommand = request.detail?.command?.trim();
  return Boolean(
    prompt &&
      prompt === (request.detail?.prompt?.trim() || request.text.trim()) &&
      (!command || !requestCommand || command === requestCommand)
  );
}

export function orderWebSessionInteractionAnswers(
  questions: WebSessionUserInputQuestion[],
  answers: WebSessionHistoryAnswerEntry[]
) {
  const byId = new Map(answers.map(answer => [answer.id, answer]));
  const ordered: WebSessionHistoryAnswerEntry[] = [];
  for (const question of questions) {
    const answer = byId.get(question.id);
    if (!answer) continue;
    ordered.push({
      ...answer,
      label: question.header?.trim() || question.question?.trim() || answer.label,
      masked: question.isSecret || answer.masked,
    });
    byId.delete(question.id);
  }
  return [...ordered, ...byId.values()];
}

export function projectWebSessionInteractionTimeline(blocks: WebSessionBlock[]): WebSessionBlock[] {
  const projected: WebSessionBlock[] = [];
  const pending = new Set<number>();
  const pendingById = new Map<string, Set<number>>();
  const pendingByRun = new Map<string, Set<number>>();
  let lastUserIndex = -1;
  for (const block of blocks) {
    if (block.kind === 'user') {
      lastUserIndex = projected.length;
      pending.clear();
    }
    const kind = getWebSessionInteractionKind(block);
    const detail = block.detail;
    if (kind && detail?.type === `${kind}_request`) {
      pending.add(projected.length);
      indexRequest(
        pendingById,
        `${kind}:${getWebSessionInteractionRequestId(block)}`,
        projected.length
      );
      if (block.runId) indexRequest(pendingByRun, block.runId, projected.length);
    }
    if (kind && detail?.type === `${kind}_response`) {
      const id = sourceRequestId(block);
      const candidates = id ? pendingById.get(`${kind}:${id}`) : pending;
      const matches = candidates
        ? [...candidates].filter(index =>
            matchesRequest(projected[index]!, block, index < lastUserIndex)
          )
        : [];
      if (matches.length === 1) {
        const index = matches[0]!;
        const request = projected[index]!;
        const questions = request.detail?.questions ?? detail.questions;
        projected[index] = {
          ...request,
          itemType: block.itemType,
          text: [request.text, block.text].filter(Boolean).join('\n'),
          interactionResponse: { id: block.id, key: block.key, timestamp: block.timestamp },
          interactionEnded: false,
          payload:
            kind === 'user_input'
              ? { act: block.payload?.act, err: block.payload?.err }
              : block.payload,
          detail: {
            ...detail,
            prompt: request.detail?.prompt?.trim() || detail.prompt || request.text,
            command:
              request.detail?.command?.trim() ||
              detail.command ||
              (typeof block.payload?.command === 'string' ? block.payload.command : undefined),
            approvalKind: request.detail?.approvalKind || detail.approvalKind,
            questions,
            answers:
              detail.answers && orderWebSessionInteractionAnswers(questions ?? [], detail.answers),
          },
        };
        pending.delete(index);
        pendingById.get(`${kind}:${getWebSessionInteractionRequestId(request)}`)?.delete(index);
        if (request.runId) pendingByRun.get(request.runId)?.delete(index);
        continue;
      }
    }
    if (
      block.runId &&
      (block.itemType === 'run_done' ||
        block.itemType === 'run_fail' ||
        block.itemType === 'run_abort') &&
      block.payload?.reason !== 'process_restart'
    ) {
      for (const index of pendingByRun.get(block.runId) ?? []) {
        projected[index] = { ...projected[index]!, interactionEnded: true };
        pending.delete(index);
      }
      pendingByRun.delete(block.runId);
    }
    projected.push(block);
  }
  return projected;
}

function indexRequest(index: Map<string, Set<number>>, key: string, position: number) {
  const positions = index.get(key) ?? new Set<number>();
  positions.add(position);
  index.set(key, positions);
}
