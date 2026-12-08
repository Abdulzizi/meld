use std::path::{Path, PathBuf};

use matrix_sdk::{
    authentication::matrix::MatrixSession, sliding_sync::VersionBuilder, Client,
};
use serde::{Deserialize, Serialize};

use crate::dto::Session;

use super::media::media_cache_dir;

#[derive(Serialize, Deserialize)]
pub struct PersistedSession {
    pub homeserver_url: String,
    pub session: MatrixSession,
}

pub fn store_path(data_dir: &Path) -> PathBuf {
    data_dir.join("matrix_store")
}

pub fn session_path(data_dir: &Path) -> PathBuf {
    data_dir.join("session.json")
}

pub fn bridge_cache_path(data_dir: &Path) -> PathBuf {
    data_dir.join("bridge_cache.json")
}

pub async fn build_client(homeserver_url: &str, store_path: &Path) -> Result<Client, String> {
    Client::builder()
        .homeserver_url(homeserver_url)
        .respect_login_well_known(false)
        .sqlite_store(store_path, None)
        .sliding_sync_version_builder(VersionBuilder::Unstable)
        .build()
        .await
        .map_err(|e| e.to_string())
}

pub fn load_persisted_session(path: &Path) -> Result<Option<PersistedSession>, String> {
    match std::fs::read(path) {
        Ok(bytes) => serde_json::from_slice(&bytes)
            .map(Some)
            .map_err(|e| e.to_string()),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(None),
        Err(e) => Err(e.to_string()),
    }
}

pub fn save_persisted_session(path: &Path, persisted: &PersistedSession) -> Result<(), String> {
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent).map_err(|e| e.to_string())?;
    }
    let json = serde_json::to_vec(persisted).map_err(|e| e.to_string())?;
    std::fs::write(path, json).map_err(|e| e.to_string())?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(path, std::fs::Permissions::from_mode(0o600))
            .map_err(|e| e.to_string())?;
    }
    Ok(())
}

pub fn clear_store_and_bridge_cache(data_dir: &Path) -> Result<(), String> {
    remove_dir_if_exists(&store_path(data_dir))?;
    remove_dir_if_exists(&media_cache_dir(data_dir))?;
    remove_file_if_exists(&bridge_cache_path(data_dir))?;
    Ok(())
}

pub fn clear_persisted_data(data_dir: &Path) -> Result<(), String> {
    remove_file_if_exists(&session_path(data_dir))?;
    remove_file_if_exists(&bridge_cache_path(data_dir))?;
    remove_dir_if_exists(&store_path(data_dir))?;
    remove_dir_if_exists(&media_cache_dir(data_dir))?;
    remove_dir_if_exists(&data_dir.join("voice_tmp"))?;
    Ok(())
}

pub fn to_session_dto(homeserver_url: &str, session: &MatrixSession) -> Session {
    Session {
        homeserver_url: homeserver_url.to_owned(),
        user_id: session.meta.user_id.to_string(),
        device_id: session.meta.device_id.to_string(),
    }
}

fn remove_file_if_exists(path: &Path) -> Result<(), String> {
    match std::fs::remove_file(path) {
        Ok(()) => Ok(()),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(()),
        Err(e) => Err(e.to_string()),
    }
}

fn remove_dir_if_exists(path: &Path) -> Result<(), String> {
    match std::fs::remove_dir_all(path) {
        Ok(()) => Ok(()),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(()),
        Err(e) => Err(e.to_string()),
    }
}
