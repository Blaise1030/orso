//! Pure domain value objects and their invariants. No I/O, no framework types.

use std::fmt;

/// A registered project identifier.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct ProjectId(String);

impl ProjectId {
    pub fn parse(raw: impl Into<String>) -> Result<Self, String> {
        let raw = raw.into();
        if raw.is_empty() || raw.contains('/') || raw.contains('\\') || raw.contains('\0') {
            return Err(format!("invalid project id: {raw:?}"));
        }
        Ok(Self(raw))
    }
    pub fn as_str(&self) -> &str {
        &self.0
    }
}

impl fmt::Display for ProjectId {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

/// A chat identifier within a project.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct ChatId(String);

impl ChatId {
    pub fn parse(raw: impl Into<String>) -> Result<Self, String> {
        let raw = raw.into();
        if raw.is_empty() || raw.contains('/') || raw.contains('\0') {
            return Err(format!("invalid chat id: {raw:?}"));
        }
        Ok(Self(raw))
    }
    pub fn as_str(&self) -> &str {
        &self.0
    }
}

impl fmt::Display for ChatId {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

/// A git branch naming a change. Mirrors the subset of `git check-ref-format`
/// rules the daemon relies on.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct ChangeBranch(String);

impl ChangeBranch {
    pub fn parse(raw: impl Into<String>) -> Result<Self, String> {
        let raw = raw.into();
        let invalid = raw.is_empty()
            || raw.starts_with('-')
            || raw.starts_with('.')
            || raw.ends_with('.')
            || raw.ends_with(".lock")
            || raw.contains("..")
            || raw.contains(' ')
            || raw.contains('\0')
            || raw.chars().any(|c| c.is_control());
        if invalid {
            return Err(format!("invalid change branch: {raw:?}"));
        }
        Ok(Self(raw))
    }
    pub fn as_str(&self) -> &str {
        &self.0
    }
    /// Whether this is the project's default branch `default` (the live site), in any letter
    /// case: on a case-insensitive filesystem `Main` lands on `main`.
    pub fn is_default(&self, default: &str) -> bool {
        self.0.eq_ignore_ascii_case(default)
    }
}

impl fmt::Display for ChangeBranch {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn project_id_rejects_separators_and_empty() {
        assert!(ProjectId::parse("site-1").is_ok());
        assert!(ProjectId::parse("").is_err());
        assert!(ProjectId::parse("a/b").is_err());
    }

    #[test]
    fn change_branch_rules() {
        assert!(ChangeBranch::parse("change/add-faq").is_ok());
        assert!(ChangeBranch::parse("main").unwrap().is_default("main"));
        assert!(ChangeBranch::parse("Master").unwrap().is_default("master"));
        assert!(!ChangeBranch::parse("main").unwrap().is_default("master"));
        assert!(ChangeBranch::parse("").is_err());
        assert!(ChangeBranch::parse("-bad").is_err());
        assert!(ChangeBranch::parse("a..b").is_err());
        assert!(ChangeBranch::parse("has space").is_err());
    }
}
