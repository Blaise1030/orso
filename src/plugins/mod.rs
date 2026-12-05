//! The partner-plugin catalog: signed catalog types, signature check and filtering.

pub mod catalog;

pub use catalog::{
    compiled_public_key, decode_public_key, parse_entries, valid_id, verify, CatalogEntry,
    Category, EnvVar, McpSpec, Partner, SkillRef,
};
