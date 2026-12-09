//! Infrastructure layer: adapters implementing application ports over
//! external systems (git CLI, filesystem, GitHub API, process supervision).
//!
//! Existing subsystem modules (`git`, `fs`, `github`, `events`, `runtime`,
//! `chat`, `devserver`, `projects`, `watch`, `terminal`) are infrastructure
//! by classification; the adapters here are the canonical seam callers use.

pub mod events;
pub mod filesystem;
pub mod git;
pub mod github;
pub mod image_type;
pub mod projects;

pub use events::EventAdapter;
pub use filesystem::FileAdapter;
pub use git::GitAdapter;
pub use github::GithubAdapter;
pub use projects::ProjectAdapter;
