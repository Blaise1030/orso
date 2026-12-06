//! Project adapter: implements `ProjectPort` over `ProjectRegistry`.

use std::path::PathBuf;
use std::sync::Arc;

use crate::application::ports::ProjectPort;
use crate::domain::ProjectId;
use crate::error::ApiError;
use crate::projects::ProjectRegistry;

#[derive(Clone)]
pub struct ProjectAdapter(pub Arc<ProjectRegistry>);

impl ProjectPort for ProjectAdapter {
    fn project_dir<'a>(
        &'a self,
        id: &'a ProjectId,
    ) -> std::pin::Pin<Box<dyn std::future::Future<Output = Result<PathBuf, ApiError>> + Send + 'a>>
    {
        let registry = self.0.clone();
        let id = id.as_str().to_owned();
        Box::pin(async move {
            registry
                .get(&id)
                .await
                .map(|p| p.dir)
                .ok_or_else(|| ApiError::enoent(format!("no such project: {id}")))
        })
    }
}
