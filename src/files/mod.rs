//! The project file browser: the read-only file tree and file reads behind the code tab.
//!
//! `http` holds the `/api/tree` and `/api/file` routes, re-exported as `crate::http::files`.
//! The sandboxed reads themselves are in `crate::fs`, which Platform owns because the content
//! module and the `FilePort` adapter use it too.

pub mod http;
