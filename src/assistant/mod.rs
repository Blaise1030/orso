//! The coding assistants orso runs: which CLIs it can launch (`providers`) and the managed
//! runtimes it downloads, verifies and resolves for them (`runtime`).
//!
//! The chat itself (agent processes, history, routes) is the `chat` module; assistant setup
//! routes are in `crate::settings::http::setup`.

pub mod providers;
pub mod runtime;
