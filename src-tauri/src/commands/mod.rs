use matrix_sdk::store::RoomLoadSettings;
use tauri::{AppHandle, Manager, State};

use crate::{
    core::{
        session::{
            build_client, clear_persisted_data, clear_store_and_bridge_cache,
            load_persisted_session, save_persisted_session, session_path, store_path,
            to_session_dto, PersistedSession,
        },
        start_active_session,
        sync::collect_joined_summaries,
        AppState,
    },
    dto::{RoomSummary, Session},
};

#[tauri::command]
pub fn ping() -> &'static str {
    "ok"
}

#[tauri::command]
pub async fn login(
    app: AppHandle,
    state: State<'_, AppState>,
    homeserver_url: String,
    username: String,
    password: String,
) -> Result<Session, String> {
    let mut guard = state.active.lock().await;
    if let Some(prev) = guard.take() {
        let client = prev.shutdown().await;
        drop(client);
    }

    let data_dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    std::fs::create_dir_all(&data_dir).map_err(|e| e.to_string())?;
    clear_store_and_bridge_cache(&data_dir)?;

    let client = build_client(&homeserver_url, &store_path(&data_dir)).await?;

    client
        .matrix_auth()
        .login_username(&username, &password)
        .initial_device_display_name("Meld")
        .send()
        .await
        .map_err(|e| e.to_string())?;

    let matrix_session = client
        .matrix_auth()
        .session()
        .ok_or_else(|| "missing matrix session after login".to_owned())?;

    let session_dto = to_session_dto(&homeserver_url, &matrix_session);
    save_persisted_session(
        &session_path(&data_dir),
        &PersistedSession {
            homeserver_url,
            session: matrix_session,
        },
    )?;

    let active = start_active_session(app, &data_dir, client, session_dto.clone()).await?;
    *guard = Some(active);

    Ok(session_dto)
}

#[tauri::command]
pub async fn logout(state: State<'_, AppState>) -> Result<(), String> {
    let mut guard = state.active.lock().await;
    if let Some(active) = guard.take() {
        let client = active.shutdown().await;
        let _ = client.matrix_auth().logout().await;
        drop(client);
    }
    clear_persisted_data(&state.data_dir)?;
    Ok(())
}

#[tauri::command]
pub async fn restore_session(
    app: AppHandle,
    state: State<'_, AppState>,
) -> Result<Option<Session>, String> {
    let mut guard = state.active.lock().await;
    if let Some(active) = guard.as_ref() {
        return Ok(Some(active.session.clone()));
    }

    let data_dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    let persisted = match load_persisted_session(&session_path(&data_dir))? {
        Some(p) => p,
        None => return Ok(None),
    };

    let client = build_client(&persisted.homeserver_url, &store_path(&data_dir)).await?;
    let session_dto = to_session_dto(&persisted.homeserver_url, &persisted.session);

    client
        .matrix_auth()
        .restore_session(persisted.session, RoomLoadSettings::default())
        .await
        .map_err(|e| e.to_string())?;

    let active = start_active_session(app, &data_dir, client, session_dto.clone()).await?;
    *guard = Some(active);

    Ok(Some(session_dto))
}

#[tauri::command]
pub async fn rooms_snapshot(state: State<'_, AppState>) -> Result<Vec<RoomSummary>, String> {
    let (client, bridge_cache) = {
        let guard = state.active.lock().await;
        let active = guard
            .as_ref()
            .ok_or_else(|| "no active session".to_owned())?;
        (active.client.clone(), active.bridge_cache.clone())
    };

    Ok(collect_joined_summaries(&client, &bridge_cache).await)
}
