/**
 * Domain layer (web): pure wire types and rules shared with the daemon.
 *
 * No I/O, no Vue, no `fetch`/socket imports. The canonical definitions still
 * live in `@/core/types` during the strangler migration; import domain types
 * from here in new code. Enforced by `src/architecture.test.ts`.
 */
export {
  ERROR_CODES,
  type Change,
  type ChatHistory,
  type ChatSummary,
  type Checkpoint,
  type CheckpointLog,
  type ContentCollection,
  type ContentEntry,
  type ContentEntrySummary,
  type DesignDoc,
  type DesignTokens,
  type ErrorCode,
  type FileContent,
  type GithubRepo,
  type GithubStatus,
  type Health,
  type Project,
  type ReviewDetail,
  type ReviewItem,
  type SettingsDoc,
  type SetupStatus,
  type Tree,
} from "@/core/types";

/** Pure domain rule: an error code the UI treats as "not signed in / no access". */
export function isAuthError(code: string): boolean {
  return code === "UNAUTH" || code === "SANDBOX";
}
