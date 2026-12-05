//! Filesystem adapter: implements `FilePort` over `crate::fs`.

use std::path::Path;

use crate::application::ports::FilePort;
use crate::error::ApiError;

#[derive(Debug, Default, Clone, Copy)]
pub struct FileAdapter;

impl FilePort for FileAdapter {
    fn read_file<'a>(
        &'a self,
        root: &'a Path,
        rel: &'a str,
    ) -> std::pin::Pin<
        Box<dyn std::future::Future<Output = Result<crate::fs::FileContent, ApiError>> + Send + 'a>,
    > {
        Box::pin(crate::fs::read_file(root, rel))
    }
}
