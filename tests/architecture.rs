//! Clean-architecture conformance: layer dependencies point inward only.
//!
//! `domain` < `application` < {`infrastructure`, `interfaces`}, wired by
//! `composition`. See `docs/architecture.md`.

use std::path::{Path, PathBuf};

fn read(rel: &str) -> String {
    let path = Path::new(env!("CARGO_MANIFEST_DIR")).join(rel);
    std::fs::read_to_string(&path).unwrap_or_else(|e| panic!("read {}: {e}", path.display()))
}

fn layer_files(layer: &str) -> Vec<PathBuf> {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("src")
        .join(layer);
    let mut out = Vec::new();
    let mut stack = vec![dir];
    while let Some(d) = stack.pop() {
        for entry in std::fs::read_dir(&d).unwrap() {
            let p = entry.unwrap().path();
            if p.is_dir() {
                stack.push(p);
            } else if p.extension().is_some_and(|e| e == "rs") {
                out.push(p);
            }
        }
    }
    out
}

fn contains_any(files: &[PathBuf], needles: &[&str]) -> Vec<String> {
    let mut hits = Vec::new();
    for f in files {
        let text = std::fs::read_to_string(f).unwrap();
        for n in needles {
            if text.contains(n) {
                hits.push(format!("{} contains {n:?}", f.display()));
            }
        }
    }
    hits
}

#[test]
fn domain_has_no_io_or_framework_deps() {
    let hits = contains_any(
        &layer_files("domain"),
        &[
            "tokio::",
            "axum",
            "reqwest",
            "std::fs",
            "std::process",
            "crate::infrastructure",
            "crate::interfaces",
            "crate::application",
            "crate::http",
        ],
    );
    assert!(hits.is_empty(), "domain layer violations: {hits:?}");
}

#[test]
fn application_depends_only_on_domain() {
    let hits = contains_any(
        &layer_files("application"),
        &[
            "crate::infrastructure",
            "crate::interfaces",
            "axum::",
            "crate::http::",
            "crate::state",
        ],
    );
    assert!(hits.is_empty(), "application layer violations: {hits:?}");
}

#[test]
fn interfaces_do_not_reach_into_infrastructure_internals() {
    // Phase 1: interfaces may still use AppState (strangler), but new code
    // must not import adapter implementations directly.
    let hits = contains_any(
        &layer_files("interfaces"),
        &[
            "GitAdapter",
            "FileAdapter",
            "ProjectAdapter",
            "GithubAdapter",
        ],
    );
    assert!(
        hits.is_empty(),
        "interfaces->infrastructure leaks: {hits:?}"
    );
}

#[test]
fn composition_is_the_router_entry_point() {
    let lib = read("src/lib.rs");
    assert!(
        lib.contains("composition::build_router"),
        "lib.rs must serve via the composition root"
    );
}

#[test]
fn domain_owns_error_code() {
    let error = read("src/error.rs");
    assert!(
        error.contains("pub use crate::domain::ErrorCode"),
        "src/error.rs must re-export the domain ErrorCode, not redefine it"
    );
}
