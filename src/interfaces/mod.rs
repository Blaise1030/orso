//! Interfaces layer: transport adapters (HTTP, CLI, ctl).
//!
//! Handlers here parse transport input, call application use-cases, and map
//! results to transport output (the `{error:{code,message}}` envelope over
//! HTTP, JSON over ctl, exit codes over the CLI). They contain no domain
//! rules and perform no I/O except through application ports / `AppState`
//! during the strangler migration.

pub mod http;
