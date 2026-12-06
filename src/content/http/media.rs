//! The media library routes (`/api/projects/{id}/media/{library}`), wired in `src/http/mod.rs`
//! as `content::media`.
//!
//! - `GET ?path=&page=&perPage=` → a [`MediaListing`] of the folder `path` (library-relative).
//! - `POST` multipart: a `branch` part, an optional `path` part (folder), and one `file` part per
//!   upload → `{files: [MediaFile]}`.
//! - `DELETE` JSON `{branch, path}` → `{path}`.
use crate::content::images;
use crate::content::media::{self, MediaFile, MediaListing, MediaUpload};
use crate::http::{project_dir, query_or_badreq};
use crate::{error::ApiError, state::AppState};
use axum::body::Bytes;
use axum::extract::{rejection::QueryRejection, Multipart, Path, Query, State};
use axum::Json;
use serde::Deserialize;
use serde_json::{json, Value};

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ListQuery {
    #[serde(default)]
    path: String,
    page: Option<usize>,
    per_page: Option<usize>,
}

/// `GET /api/projects/{id}/media/{library}`
pub async fn list(
    State(state): State<AppState>,
    Path((id, library)): Path<(String, String)>,
    q: Result<Query<ListQuery>, QueryRejection>,
) -> Result<Json<MediaListing>, ApiError> {
    let q = query_or_badreq(q)?;
    let root = project_dir(&state, &id).await?;
    Ok(Json(media::list(
        &root, &library, &q.path, q.page, q.per_page,
    )?))
}

/// `POST /api/projects/{id}/media/{library}`
pub async fn upload(
    State(state): State<AppState>,
    Path((id, library)): Path<(String, String)>,
    mut form: Multipart,
) -> Result<Json<Value>, ApiError> {
    let form_error = |e: axum::extract::multipart::MultipartError| {
        let status = e.status();
        let error = ApiError::badreq(format!("invalid multipart body: {}", e.body_text()));
        if status == 413 {
            error.with_status(413).with_reason("request_too_large")
        } else {
            error
        }
    };
    let mut branch = None;
    let mut folder = String::new();
    let mut uploads = vec![];
    while let Some(mut field) = form.next_field().await.map_err(form_error)? {
        match field.name().unwrap_or_default() {
            "branch" => branch = Some(field.text().await.map_err(form_error)?),
            "path" => folder = field.text().await.map_err(form_error)?,
            "file" => {
                if uploads.len() >= images::MAX_IMAGES {
                    return Err(ApiError::badreq(format!(
                        "upload at most {} files at once",
                        images::MAX_IMAGES
                    )));
                }
                let filename = field.file_name().unwrap_or("file").to_string();
                let mut bytes = Vec::new();
                while let Some(chunk) = field.chunk().await.map_err(form_error)? {
                    if bytes.len() + chunk.len() > images::MAX_IMAGE_BYTES {
                        return Err(images::too_large(&filename));
                    }
                    bytes.extend_from_slice(&chunk);
                }
                uploads.push(MediaUpload { filename, bytes });
            }
            other => {
                return Err(ApiError::badreq(format!(
                    "unexpected multipart part {other:?}"
                )))
            }
        }
    }
    let branch = branch.ok_or_else(|| ApiError::badreq("branch is required"))?;
    let files: Vec<MediaFile> =
        media::upload(&state, &id, &library, &branch, &folder, uploads).await?;
    Ok(Json(json!({ "files": files })))
}

#[derive(Deserialize)]
struct DeleteBody {
    branch: String,
    path: String,
}

/// `DELETE /api/projects/{id}/media/{library}`
pub async fn delete(
    State(state): State<AppState>,
    Path((id, library)): Path<(String, String)>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let b: DeleteBody = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected JSON body {{branch, path}}: {e}")))?;
    media::delete(&state, &id, &library, &b.branch, &b.path).await?;
    Ok(Json(json!({ "path": b.path })))
}
