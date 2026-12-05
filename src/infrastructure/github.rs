//! GitHub adapter: implements `GithubPort` over `GithubAuth`.

use std::sync::Arc;

use crate::application::ports::GithubPort;
use crate::github::GithubAuth;

#[derive(Clone)]
pub struct GithubAdapter(pub Arc<GithubAuth>);

impl GithubPort for GithubAdapter {
    fn clone_url(&self, repo: &str) -> String {
        self.0.clone_url(repo)
    }
}
