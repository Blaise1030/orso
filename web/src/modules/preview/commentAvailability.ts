/** The first bridge version that can take canvas comments (comment mode, anchored pins). */
export const COMMENT_BRIDGE_VERSION = 4;

/** What the app knows about one canvas frame's page. */
export interface FrameHealth {
  /** The bridge's `version` from its `ready` message; unset until the bridge has answered. */
  version?: number;
  /** The page shows the dev server's build-error overlay. */
  buildError: boolean;
  /** The page loaded but its bridge never answered: nothing is running behind it. */
  silent: boolean;
}

/**
 * Why a frame can't take comments, for the designer to read; `null` when it can. A frame that
 * has not answered yet is not disabled: only a bridge that is too old, a build error, or a
 * page whose bridge stayed silent after it loaded are.
 */
export function commentDisabledReason(health: FrameHealth): string | null {
  if (health.version !== undefined && health.version < COMMENT_BRIDGE_VERSION) return "Remove the old Orso integration from this site";
  if (health.buildError) return "This page failed to build. Fix the error to comment.";
  if (health.version === undefined && health.silent) return "This page isn't running: it failed to build, or the dev server is stopped.";
  return null;
}
