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

// --- Every git process starts in `src/git.rs` (managed git, F2.2) ----------------------------

/// Places outside `src/git.rs` allowed to start a process named `git`: `(file, code)`.
const GIT_SPAWN_EXCEPTIONS: &[(&str, &str)] = &[
    // The git shim execs the real git the daemon chose for it (`ORSO_REAL_GIT`).
    ("src/git_shim.rs", "std::process::Command::new(&git)"),
];

/// `text` with comments, and every item under `#[cfg(test)]`, blanked to spaces. Newlines stay,
/// so line numbers still match the file.
fn production_code(text: &str) -> String {
    let bytes = text.as_bytes();
    let mut out = bytes.to_vec();
    let blank = |out: &mut Vec<u8>, from: usize, to: usize| {
        for b in &mut out[from..to] {
            if *b != b'\n' {
                *b = b' ';
            }
        }
    };
    // Comments first; strings and char literals are skipped so `"//"` stays code.
    let mut i = 0;
    while i < bytes.len() {
        match bytes[i] {
            b'/' if bytes.get(i + 1) == Some(&b'/') => {
                let end = text[i..].find('\n').map_or(bytes.len(), |n| i + n);
                blank(&mut out, i, end);
                i = end;
            }
            b'/' if bytes.get(i + 1) == Some(&b'*') => {
                let end = text[i + 2..]
                    .find("*/")
                    .map_or(bytes.len(), |n| i + 2 + n + 2);
                blank(&mut out, i, end);
                i = end;
            }
            b'"' => i = skip_string(bytes, i),
            b'\'' => i = skip_char(bytes, i),
            _ => i += 1,
        }
    }
    // Then test-only items: from the attribute to the end of the item it is on.
    let code = String::from_utf8(out.clone()).unwrap();
    let mut from = 0;
    while let Some(at) = code[from..].find("#[cfg(test)]").map(|n| from + n) {
        let end = item_end(code.as_bytes(), at + "#[cfg(test)]".len());
        blank(&mut out, at, end);
        from = end;
    }
    String::from_utf8(out).unwrap()
}

/// The index after the string literal whose opening `"` is at `start` (raw strings included).
fn skip_string(bytes: &[u8], start: usize) -> usize {
    let hashes = bytes[..start]
        .iter()
        .rev()
        .take_while(|b| **b == b'#')
        .count();
    let raw = start > hashes && bytes[start - hashes - 1] == b'r';
    let mut i = start + 1;
    while i < bytes.len() {
        match bytes[i] {
            b'\\' if !raw => i += 2,
            b'"' if !raw => return i + 1,
            b'"' if bytes[i + 1..]
                .iter()
                .take(hashes)
                .filter(|b| **b == b'#')
                .count()
                == hashes =>
            {
                return i + 1 + hashes;
            }
            _ => i += 1,
        }
    }
    bytes.len()
}

/// The index after the char literal at `start`, or after the `'` of a lifetime.
fn skip_char(bytes: &[u8], start: usize) -> usize {
    let close_from = |from: usize| {
        bytes[from.min(bytes.len())..]
            .iter()
            .position(|b| *b == b'\'')
            .map_or(bytes.len(), |n| from + n + 1)
    };
    match bytes.get(start + 1) {
        // `'\n'`, `'\''`, `'\u{1f}'`: the escaped char never closes it.
        Some(b'\\') => close_from(start + 3),
        Some(&first) => {
            let width = match first {
                0xf0.. => 4,
                0xe0.. => 3,
                0xc0.. => 2,
                _ => 1,
            };
            if bytes.get(start + 1 + width) == Some(&b'\'') {
                start + 1 + width + 1
            } else {
                // A lifetime.
                start + 1
            }
        }
        None => bytes.len(),
    }
}

/// The index after the item that starts at `from`: its `;`, or its matching `}`.
fn item_end(code: &[u8], from: usize) -> usize {
    let mut depth = 0usize;
    let mut i = from;
    while i < code.len() {
        match code[i] {
            b'"' => {
                i = skip_string(code, i);
                continue;
            }
            b'\'' => {
                i = skip_char(code, i);
                continue;
            }
            b'#' if depth == 0 && code.get(i + 1) == Some(&b'[') => {
                // Another attribute on the same item.
                let close = code[i..].iter().position(|b| *b == b']').unwrap_or(0);
                i += close + 1;
                continue;
            }
            b';' if depth == 0 => return i + 1,
            b'{' | b'(' | b'[' => depth += 1,
            b'}' | b')' | b']' => {
                depth = depth.saturating_sub(1);
                if depth == 0 && code[i] == b'}' {
                    return i + 1;
                }
            }
            _ => {}
        }
        i += 1;
    }
    code.len()
}

/// Each `Command::new(…)` in `text`'s production code that starts `git`: `"git"`, a path ending
/// in `/git`, or a value named `git`. Written as `line: code`. A check by reading, not a proof:
/// a constant (`Command::new(GIT)`) or a built string (`"git".to_owned()`) gets past it, and
/// only `#[cfg(test)]` exactly is treated as test code.
fn git_spawns(text: &str) -> Vec<(usize, String)> {
    let code = production_code(text);
    let mut hits = Vec::new();
    let mut from = 0;
    while let Some(at) = code[from..].find("Command::new(").map(|n| from + n) {
        let open = at + "Command::new(".len();
        let close = code[open..].find(')').map_or(code.len(), |n| open + n);
        let arg: String = code[open..close].split_whitespace().collect();
        let literal = arg
            .strip_prefix('r')
            .unwrap_or(&arg)
            .trim_matches('#')
            .strip_prefix('"')
            .and_then(|a| a.strip_suffix('"'));
        // `"git"`, a path to one (`"/usr/bin/git"`), or a value named `git`.
        let starts_git = literal.is_some_and(|l| l == "git" || l.ends_with("/git"))
            || matches!(arg.as_str(), "git" | "&git");
        if starts_git {
            let start = code[..at]
                .rfind(|c: char| !(c.is_alphanumeric() || c == '_' || c == ':'))
                .map_or(0, |n| n + 1);
            let line = code[..at].matches('\n').count() + 1;
            hits.push((line, format!("{}{arg})", &code[start..open])));
        }
        from = open;
    }
    hits
}

fn src_files() -> Vec<PathBuf> {
    let mut files = layer_files("");
    files.sort();
    files
}

#[test]
fn only_git_rs_starts_git() {
    let root = Path::new(env!("CARGO_MANIFEST_DIR"));
    let mut found = Vec::new();
    for file in src_files() {
        let rel = file
            .strip_prefix(root)
            .unwrap()
            .to_string_lossy()
            .into_owned();
        if rel == "src/git.rs" {
            continue;
        }
        let mut excepted = std::collections::HashSet::new();
        for (line, code) in git_spawns(&std::fs::read_to_string(&file).unwrap()) {
            let key = (rel.as_str(), code.as_str());
            // Each exception covers one place: a second copy of it is a new git spawn.
            if !GIT_SPAWN_EXCEPTIONS.contains(&key) || !excepted.insert(code.clone()) {
                found.push(format!("{rel}:{line}: {code}"));
            }
        }
    }
    assert!(
        found.is_empty(),
        "start git with crate::git::command() or std_command(), so it runs the managed git:\n{}",
        found.join("\n")
    );
}

#[test]
fn the_git_spawn_check_catches_every_spelling_and_skips_test_code() {
    let fixture = read("tests/fixtures/architecture/spawns_git.rs");
    let lines: Vec<usize> = git_spawns(&fixture).into_iter().map(|(l, _)| l).collect();
    let marked: Vec<usize> = fixture
        .lines()
        .enumerate()
        .filter(|(_, l)| l.trim_end().ends_with("// caught"))
        .map(|(n, _)| n + 1)
        .collect();
    assert_eq!(lines, marked);
    assert!(fixture.contains("std::process::Command::new(\"git\") // caught"));
}

#[test]
fn the_shim_exception_is_still_there() {
    // An exception that matches nothing would hide a second one later.
    let (file, code) = GIT_SPAWN_EXCEPTIONS[0];
    let spawns = git_spawns(&read(file));
    assert!(
        spawns.iter().any(|(_, c)| c == code),
        "{file} no longer has {code}: {spawns:?}"
    );
}
