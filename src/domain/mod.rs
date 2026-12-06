//! Domain layer: pure types, value objects, and invariants.
//!
//! This layer must not perform I/O and must not depend on `application`,
//! `infrastructure`, or `interfaces`. Enforced by `tests/architecture.rs`.

pub mod error;
pub mod ids;

pub use error::ErrorCode;
pub use ids::{ChangeBranch, ChatId, ProjectId};
