//! Application use-cases: orchestrate domain + ports, no I/O of their own.

use std::path::PathBuf;
use std::sync::Arc;

use crate::domain::ProjectId;
use crate::error::ApiError;

use super::ports::{GitPort, ProjectPort};

/// Resolve a project id to its directory, or `ENOENT`.
pub async fn get_project_dir(
    projects: &dyn ProjectPort,
    id: &ProjectId,
) -> Result<PathBuf, ApiError> {
    projects.project_dir(id).await
}

/// List the paths changed in a project's working tree.
pub async fn changed_paths(
    git: &dyn GitPort,
    projects: &dyn ProjectPort,
    id: &ProjectId,
) -> Result<Vec<String>, ApiError> {
    let dir = get_project_dir(projects, id).await?;
    git.changed_paths(&dir).await
}

/// Convenience bundle of the ports the daemon wires at the composition root.
#[derive(Clone)]
pub struct UseCases {
    pub git: Arc<dyn GitPort>,
    pub projects: Arc<dyn ProjectPort>,
}

impl UseCases {
    pub async fn changed_paths(&self, id: &ProjectId) -> Result<Vec<String>, ApiError> {
        changed_paths(&*self.git, &*self.projects, id).await
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::Path;

    struct FakeProjects;
    impl ProjectPort for FakeProjects {
        fn project_dir<'a>(
            &'a self,
            id: &'a ProjectId,
        ) -> std::pin::Pin<
            Box<dyn std::future::Future<Output = Result<PathBuf, ApiError>> + Send + 'a>,
        > {
            let id = id.as_str().to_owned();
            Box::pin(async move {
                if id == "known" {
                    Ok(PathBuf::from("/tmp/known"))
                } else {
                    Err(ApiError::enoent(format!("no such project: {id}")))
                }
            })
        }
    }

    struct FakeGit;
    impl GitPort for FakeGit {
        fn changed_paths<'a>(
            &'a self,
            _dir: &'a Path,
        ) -> std::pin::Pin<
            Box<dyn std::future::Future<Output = Result<Vec<String>, ApiError>> + Send + 'a>,
        > {
            Box::pin(async { Ok(vec!["src/index.astro".to_string()]) })
        }
        fn head<'a>(
            &'a self,
            _dir: &'a Path,
        ) -> std::pin::Pin<Box<dyn std::future::Future<Output = Option<String>> + Send + 'a>>
        {
            Box::pin(async { Some("abc123".to_string()) })
        }
    }

    #[tokio::test]
    async fn changed_paths_goes_through_ports() {
        let id = ProjectId::parse("known").unwrap();
        let got = changed_paths(&FakeGit, &FakeProjects, &id).await.unwrap();
        assert_eq!(got, ["src/index.astro"]);
    }

    #[tokio::test]
    async fn unknown_project_is_enoent() {
        let id = ProjectId::parse("nope").unwrap();
        let err = changed_paths(&FakeGit, &FakeProjects, &id)
            .await
            .unwrap_err();
        assert_eq!(err.code.as_str(), "ENOENT");
    }
}
