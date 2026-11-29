export interface WebSessionTimelineScrollMetrics {
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
}

export interface WebSessionTimelineFollowState {
  autoFollowBottom: boolean;
  showJumpToBottom: boolean;
  lastScrollTop: number;
}

export interface WebSessionTimelineVisualAnchorAdjustment {
  autoFollowBottom: boolean;
  anchorMatches: boolean;
  anchorWasVisible: boolean;
  preserveOnResolution?: boolean;
  previousOffsetPx: number;
  currentOffsetPx: number;
  previousClientHeight: number;
  metrics: WebSessionTimelineScrollMetrics;
}

export interface WebSessionMobileComposerScrollState {
  lastScrollTop: number;
  lastClientHeight: number;
  upwardDistance: number;
}

export type WebSessionMobileComposerScrollAction = 'none' | 'collapse' | 'expand';

export const WEB_SESSION_TIMELINE_AT_BOTTOM_THRESHOLD_PX = 4;
export const WEB_SESSION_MOBILE_COMPOSER_AUTO_COLLAPSE_DISTANCE_PX = 80;
const WEB_SESSION_TIMELINE_SCROLL_UP_EPSILON_PX = 1;

export function shouldApplyWebSessionTimelineAutoScroll(
  scheduledVersion: number,
  currentVersion: number,
  force: boolean,
  autoFollowBottom: boolean
) {
  return scheduledVersion === currentVersion && (force || autoFollowBottom);
}

export function resolveWebSessionTimelineVisualAnchorScrollTop({
  autoFollowBottom,
  anchorMatches,
  anchorWasVisible,
  preserveOnResolution = false,
  previousOffsetPx,
  currentOffsetPx,
  previousClientHeight,
  metrics,
}: WebSessionTimelineVisualAnchorAdjustment): number | null {
  if (
    (autoFollowBottom && !preserveOnResolution) ||
    !anchorMatches ||
    !anchorWasVisible ||
    !Number.isFinite(previousOffsetPx) ||
    !Number.isFinite(currentOffsetPx) ||
    !Number.isFinite(previousClientHeight) ||
    !Number.isFinite(metrics.scrollTop) ||
    !Number.isFinite(metrics.scrollHeight) ||
    !Number.isFinite(metrics.clientHeight) ||
    (!preserveOnResolution &&
      Math.abs(previousClientHeight - metrics.clientHeight) >
        WEB_SESSION_TIMELINE_SCROLL_UP_EPSILON_PX)
  ) {
    return null;
  }

  const maxScrollTop = Math.max(0, metrics.scrollHeight - metrics.clientHeight);
  const targetScrollTop =
    normalizeScrollTop(metrics.scrollTop) + currentOffsetPx - previousOffsetPx;
  return Math.min(maxScrollTop, Math.max(0, targetScrollTop));
}

function normalizeScrollTop(value: number) {
  return Number.isFinite(value) ? Math.max(0, value) : 0;
}

export function getWebSessionTimelineBottomDistance(metrics: WebSessionTimelineScrollMetrics) {
  const scrollTop = normalizeScrollTop(metrics.scrollTop);
  const scrollHeight = Number.isFinite(metrics.scrollHeight)
    ? Math.max(0, metrics.scrollHeight)
    : 0;
  const clientHeight = Number.isFinite(metrics.clientHeight)
    ? Math.max(0, metrics.clientHeight)
    : 0;
  return Math.max(0, scrollHeight - (scrollTop + clientHeight));
}

export function isWebSessionTimelineAtBottom(metrics: WebSessionTimelineScrollMetrics) {
  return (
    getWebSessionTimelineBottomDistance(metrics) <= WEB_SESSION_TIMELINE_AT_BOTTOM_THRESHOLD_PX
  );
}

export function createWebSessionTimelineFollowState(
  metrics: WebSessionTimelineScrollMetrics,
  autoFollowBottom = true
): WebSessionTimelineFollowState {
  const atBottom = isWebSessionTimelineAtBottom(metrics);
  const follow = autoFollowBottom || atBottom;
  return {
    autoFollowBottom: follow,
    showJumpToBottom: !follow,
    lastScrollTop: normalizeScrollTop(metrics.scrollTop),
  };
}

export function resolveWebSessionTimelineFollowState(
  previous: WebSessionTimelineFollowState,
  metrics: WebSessionTimelineScrollMetrics
): WebSessionTimelineFollowState {
  const scrollTop = normalizeScrollTop(metrics.scrollTop);
  const atBottom = isWebSessionTimelineAtBottom(metrics);
  const movedUp = scrollTop < previous.lastScrollTop - WEB_SESSION_TIMELINE_SCROLL_UP_EPSILON_PX;

  if (atBottom) {
    return {
      autoFollowBottom: true,
      showJumpToBottom: false,
      lastScrollTop: scrollTop,
    };
  }

  if (movedUp) {
    return {
      autoFollowBottom: false,
      showJumpToBottom: true,
      lastScrollTop: scrollTop,
    };
  }

  return {
    autoFollowBottom: previous.autoFollowBottom,
    showJumpToBottom: !previous.autoFollowBottom,
    lastScrollTop: scrollTop,
  };
}

export function createWebSessionMobileComposerScrollState(
  metrics: WebSessionTimelineScrollMetrics
): WebSessionMobileComposerScrollState {
  return {
    lastScrollTop: normalizeScrollTop(metrics.scrollTop),
    lastClientHeight: Math.max(0, metrics.clientHeight),
    upwardDistance: 0,
  };
}

export function resolveWebSessionMobileComposerScrollState(
  previous: WebSessionMobileComposerScrollState,
  metrics: WebSessionTimelineScrollMetrics
): {
  action: WebSessionMobileComposerScrollAction;
  state: WebSessionMobileComposerScrollState;
} {
  const scrollTop = normalizeScrollTop(metrics.scrollTop);
  const clientHeight = Math.max(0, metrics.clientHeight);

  if (
    Math.abs(clientHeight - previous.lastClientHeight) > WEB_SESSION_TIMELINE_SCROLL_UP_EPSILON_PX
  ) {
    return {
      action: 'none',
      state: {
        lastScrollTop: scrollTop,
        lastClientHeight: clientHeight,
        upwardDistance: 0,
      },
    };
  }

  const delta = scrollTop - previous.lastScrollTop;

  if (delta < -WEB_SESSION_TIMELINE_SCROLL_UP_EPSILON_PX) {
    const upwardDistance = previous.upwardDistance + Math.abs(delta);
    if (upwardDistance >= WEB_SESSION_MOBILE_COMPOSER_AUTO_COLLAPSE_DISTANCE_PX) {
      return {
        action: 'collapse',
        state: {
          lastScrollTop: scrollTop,
          lastClientHeight: clientHeight,
          upwardDistance: 0,
        },
      };
    }

    return {
      action: 'none',
      state: {
        lastScrollTop: scrollTop,
        lastClientHeight: clientHeight,
        upwardDistance,
      },
    };
  }

  return {
    action: 'none',
    state: {
      lastScrollTop: scrollTop,
      lastClientHeight: clientHeight,
      upwardDistance: 0,
    },
  };
}

export function resolveWebSessionMobileComposerBottomScrollAction(
  metrics: WebSessionTimelineScrollMetrics,
  scrollDownDelta: number
): WebSessionMobileComposerScrollAction {
  if (scrollDownDelta <= WEB_SESSION_TIMELINE_SCROLL_UP_EPSILON_PX) {
    return 'none';
  }
  return isWebSessionTimelineAtBottom(metrics) ? 'expand' : 'none';
}
