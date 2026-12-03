//! Checkpoints: the history of saved turns on a change, their diffs and restore.
//!
//! `http` holds the `/api/checkpoints/*` routes, re-exported as `crate::http::checkpoints`, plus
//! the "start a change first" guard used by mutating edit paths and the shared turn-end commit
//! (`finish_turn`). The git operations themselves are in `crate::git`.

pub mod http;
