//! Domain error codes: transport-independent, no I/O.

use serde::Serialize;

/// Error codes from the spec.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "SCREAMING_SNAKE_CASE")]
pub enum ErrorCode {
    Unauth,
    Sandbox,
    Enoent,
    Conflict,
    AgentErr,
    DevserverErr,
    GitErr,
    Io,
    Badreq,
    GithubErr,
    /// GitHub projects must start a change before editing on `main`.
    ChangeRequired,
}

impl ErrorCode {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Unauth => "UNAUTH",
            Self::Sandbox => "SANDBOX",
            Self::Enoent => "ENOENT",
            Self::Conflict => "CONFLICT",
            Self::AgentErr => "AGENT_ERR",
            Self::DevserverErr => "DEVSERVER_ERR",
            Self::GitErr => "GIT_ERR",
            Self::Io => "IO",
            Self::Badreq => "BADREQ",
            Self::GithubErr => "GITHUB_ERR",
            Self::ChangeRequired => "CHANGE_REQUIRED",
        }
    }

    /// Default HTTP status for this code. Kept in domain as a pure mapping;
    /// the interfaces layer may override per-error.
    pub fn status(self) -> u16 {
        match self {
            Self::Unauth => 401,
            Self::Sandbox => 403,
            Self::Enoent => 404,
            Self::Conflict | Self::ChangeRequired => 409,
            Self::Badreq => 400,
            Self::AgentErr | Self::DevserverErr | Self::GithubErr => 502,
            Self::GitErr | Self::Io => 500,
        }
    }
}
