//! ACP chat: one long-lived agent process per chat id, streaming tabsh-shaped chunks.
//!
//! `http` holds the `/api/chat/*` routes, re-exported as `crate::http::chat`.

pub mod acp;
pub mod chunk;
pub mod durable_batch;
pub mod history;
pub mod http;
pub mod manager;
pub mod models;
pub mod normalize;
pub mod transcript;
