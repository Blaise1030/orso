//! Port traits: the seams between application and infrastructure.
//!
//! Infrastructure adapters implement these; application code depends only
//! on the traits and on `domain`. No axum/tokio/reqwest types cross here
//! beyond the futures the traits return.

use std::path::{Path, PathBuf};

use crate::domain::ProjectId;
use crate::error::ApiError;

/// Version-control operations an application use-case may need.
pub trait GitPort: Send + Sync {
    fn changed_paths<'a>(
        &'a self,
        dir: &'a Path,
    ) -> std::pin::Pin<
        Box<dyn std::future::Future<Output = Result<Vec<String>, ApiError>> + Send + 'a>,
    >;

    fn head<'a>(
        &'a self,
        dir: &'a Path,
    ) -> std::pin::Pin<Box<dyn std::future::Future<Output = Option<String>> + Send + 'a>>;
}

/// Sandboxed project-file reads.
pub trait FilePort: Send + Sync {
    fn read_file<'a>(
        &'a self,
        root: &'a Path,
        rel: &'a str,
    ) -> std::pin::Pin<
        Box<dyn std::future::Future<Output = Result<crate::fs::FileContent, ApiError>> + Send + 'a>,
    >;
}

/// Project lookup: resolves a domain id to its on-disk directory.
pub trait ProjectPort: Send + Sync {
    fn project_dir<'a>(
        &'a self,
        id: &'a ProjectId,
    ) -> std::pin::Pin<Box<dyn std::future::Future<Output = Result<PathBuf, ApiError>> + Send + 'a>>;
}

/// Domain-event publication (drives `WS /ws/events` in the interfaces layer).
pub trait EventPort: Send + Sync {
    fn emit(&self, kind: &str, payload: serde_json::Value);
}

/// GitHub identity / repo access.
pub trait GithubPort: Send + Sync {
    fn clone_url(&self, repo: &str) -> String;
}
