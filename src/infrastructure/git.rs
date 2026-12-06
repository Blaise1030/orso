//! Git adapter: implements `GitPort` over the existing `crate::git` module.

use std::path::Path;

use crate::application::ports::GitPort;
use crate::error::ApiError;

#[derive(Debug, Default, Clone, Copy)]
pub struct GitAdapter;

impl GitPort for GitAdapter {
    fn changed_paths<'a>(
        &'a self,
        dir: &'a Path,
    ) -> std::pin::Pin<
        Box<dyn std::future::Future<Output = Result<Vec<String>, ApiError>> + Send + 'a>,
    > {
        Box::pin(crate::git::changed_paths(dir))
    }

    fn head<'a>(
        &'a self,
        dir: &'a Path,
    ) -> std::pin::Pin<Box<dyn std::future::Future<Output = Option<String>> + Send + 'a>> {
        Box::pin(crate::git::head(dir))
    }
}
