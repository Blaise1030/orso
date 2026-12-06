//! HTTP interface: the axum router is the canonical HTTP entry point.
//!
//! The implementation still lives in `crate::http` during the strangler
//! migration; new handlers should be added there and re-exported here, then
//! moved behind application use-cases slice by slice (see
//! `docs/architecture.md`).

pub use crate::http::router;
