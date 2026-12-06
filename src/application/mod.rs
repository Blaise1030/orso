//! Application layer: use-cases and port traits.
//!
//! Depends on `domain` only; infrastructure implements the ports and
//! interfaces call the use-cases. Enforced by `tests/architecture.rs`.

pub mod ports;
pub mod use_cases;

pub use ports::{EventPort, FilePort, GitPort, GithubPort, ProjectPort};
pub use use_cases::UseCases;
