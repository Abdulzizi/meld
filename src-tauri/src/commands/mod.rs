use std::sync::Arc;

use matrix_sdk::{
    notification_settings::RoomNotificationMode,
    room::edit::EditedContent,
    ruma::{
        api::client::receipt::create_receipt::v3::ReceiptType,
        events::{
            room::message::{
                MessageType, RoomMessageEventContent, RoomMessageEventContentWithoutRelation,
            },
            AnyGlobalAccountDataEventContent, AnyMessageLikeEventContent,
            GlobalAccountDataEventType,
        },
        serde::Raw,
        OwnedEventId, OwnedRoomId,
    },
    store::RoomLoadSettings,
    Client, Room,
};
use matrix_sdk_ui::timeline::TimelineEventItemId;
use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Emitter, Manager, State};
use tokio::sync::{Mutex, RwLock};

use crate::{
    core::{
        session::{
            build_client, clear_persisted_data, clear_store_and_bridge_cache,
            load_persisted_session, save_persisted_session, session_path, store_path,
            to_session_dto, PersistedSession,
        },
        start_active_session,
        sync::collect_joined_summaries,
        timeline::{open_room_timeline, ActiveTimeline},
        AppState,
    },
    dto::{Folder, Network, RoomSummary, Session, TimelineItem},
};

const FOLDERS_EVENT_TYPE: &str = "org.meld.folders";

#[derive(Debug, Serialize, Deserialize)]
struct FoldersAccountData {
    version: u32,
    folders: Vec<Folder>,
}

async fn active_handles(
    state: &State<'_, AppState>,
) -> Result<
    (
        Client,
        Arc<RwLock<std::collections::HashMap<String, Network>>>,
        Arc<Mutex<Option<ActiveTimeline>>>,
    ),
    String,
> {
    let guard = state.active.lock().await;
    let active = guard
        .as_ref()
        .ok_or_else(|| "no active session".to_owned())?;
    Ok((
        active.client.clone(),
        active.bridge_cache.clone(),
        active.active_timeline.clone(),
    ))
}

fn resolve_room(client: &Client, room_id: &str) -> Result<Room, String> {
    let parsed: OwnedRoomId = room_id.parse().map_err(|e| format!("invalid room id: {e}"))?;
    client
        .get_room(&parsed)
        .ok_or_else(|| "room not found".to_owned())
}

async fn emit_rooms_snapshot(
    app: &AppHandle,
    client: &Client,
    bridge_cache: &RwLock<std::collections::HashMap<String, Network>>,
) {
    let summaries = collect_joined_summaries(client, bridge_cache).await;
    let _ = app.emit("rooms_updated", summaries);
}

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
    let (client, bridge_cache, _) = active_handles(&state).await?;
    Ok(collect_joined_summaries(&client, &bridge_cache).await)
}

#[tauri::command]
pub async fn open_room(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    limit: Option<u16>,
) -> Result<Vec<TimelineItem>, String> {
    let (client, _, active_timeline) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;

    {
        let mut tl_guard = active_timeline.lock().await;
        if let Some(prev) = tl_guard.take() {
            prev.abort();
        }
    }

    let (next_tl, items) = open_room_timeline(app, room, limit.unwrap_or(40)).await?;
    let mut tl_guard = active_timeline.lock().await;
    *tl_guard = Some(next_tl);

    Ok(items)
}

#[tauri::command]
pub async fn paginate_back(
    state: State<'_, AppState>,
    room_id: String,
) -> Result<bool, String> {
    let (_, _, active_timeline) = active_handles(&state).await?;
    let timeline = {
        let guard = active_timeline.lock().await;
        match guard.as_ref() {
            Some(active) if active.room_id == room_id => active.timeline.clone(),
            _ => return Err("room timeline is not open".to_owned()),
        }
    };

    timeline
        .paginate_backwards(40)
        .await
        .map_err(|e| e.to_string())
}

fn build_text_msgtype(body: String, formatted_body: Option<String>) -> MessageType {
    match formatted_body.filter(|html| !html.trim().is_empty()) {
        Some(html) => MessageType::text_html(body, html),
        None => MessageType::text_plain(body),
    }
}

fn parse_event_item_id(event_id: &str) -> Result<TimelineEventItemId, String> {
    let parsed: OwnedEventId = event_id
        .parse()
        .map_err(|e| format!("invalid event id: {e}"))?;
    Ok(TimelineEventItemId::EventId(parsed))
}

async fn require_active_timeline(
    active_timeline: &Arc<Mutex<Option<ActiveTimeline>>>,
    room_id: &str,
) -> Result<Arc<matrix_sdk_ui::timeline::Timeline>, String> {
    let guard = active_timeline.lock().await;
    match guard.as_ref() {
        Some(active) if active.room_id == room_id => Ok(active.timeline.clone()),
        _ => Err("room timeline is not open".to_owned()),
    }
}

#[tauri::command]
pub async fn send_text(
    state: State<'_, AppState>,
    room_id: String,
    body: String,
    formatted_body: Option<String>,
    reply_to: Option<String>,
) -> Result<(), String> {
    let trimmed = body.trim();
    if trimmed.is_empty() {
        return Ok(());
    }

    let (client, _, active_timeline) = active_handles(&state).await?;
    let msgtype = build_text_msgtype(body, formatted_body);

    let active_tl = {
        let guard = active_timeline.lock().await;
        guard
            .as_ref()
            .filter(|t| t.room_id == room_id)
            .map(|t| t.timeline.clone())
    };

    if let Some(reply_id) = reply_to.filter(|id| !id.trim().is_empty()) {
        let target: OwnedEventId = reply_id
            .parse()
            .map_err(|e| format!("invalid reply event id: {e}"))?;
        let timeline = active_tl.ok_or_else(|| "room timeline is not open".to_owned())?;
        timeline
            .send_reply(RoomMessageEventContentWithoutRelation::new(msgtype), target)
            .await
            .map_err(|e| e.to_string())?;
        return Ok(());
    }

    let content = AnyMessageLikeEventContent::RoomMessage(RoomMessageEventContent::new(msgtype));
    if let Some(timeline) = active_tl {
        timeline.send(content).await.map_err(|e| e.to_string())?;
    } else {
        let room = resolve_room(&client, &room_id)?;
        room.send(content).await.map_err(|e| e.to_string())?;
    }

    Ok(())
}

#[tauri::command]
pub async fn send_reaction(
    state: State<'_, AppState>,
    room_id: String,
    event_id: String,
    key: String,
) -> Result<bool, String> {
    if key.trim().is_empty() {
        return Err("reaction key cannot be empty".to_owned());
    }
    let (_, _, active_timeline) = active_handles(&state).await?;
    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    let item_id = parse_event_item_id(&event_id)?;
    timeline
        .toggle_reaction(&item_id, &key)
        .await
        .map_err(|e| e.to_string())
}

#[tauri::command]
pub async fn edit_message(
    state: State<'_, AppState>,
    room_id: String,
    event_id: String,
    body: String,
    formatted_body: Option<String>,
) -> Result<(), String> {
    if body.trim().is_empty() {
        return Err("message body cannot be empty".to_owned());
    }
    let (_, _, active_timeline) = active_handles(&state).await?;
    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    let item_id = parse_event_item_id(&event_id)?;
    let msgtype = build_text_msgtype(body, formatted_body);
    let content = EditedContent::RoomMessage(RoomMessageEventContentWithoutRelation::new(msgtype));
    timeline
        .edit(&item_id, content)
        .await
        .map_err(|e| e.to_string())
}

#[tauri::command]
pub async fn delete_message(
    state: State<'_, AppState>,
    room_id: String,
    event_id: String,
) -> Result<(), String> {
    let (_, _, active_timeline) = active_handles(&state).await?;
    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    let item_id = parse_event_item_id(&event_id)?;
    timeline
        .redact(&item_id, None)
        .await
        .map_err(|e| e.to_string())
}

#[tauri::command]
pub async fn mark_read(state: State<'_, AppState>, room_id: String) -> Result<(), String> {
    let (_, _, active_timeline) = active_handles(&state).await?;
    let active_tl = {
        let guard = active_timeline.lock().await;
        guard
            .as_ref()
            .filter(|t| t.room_id == room_id)
            .map(|t| t.timeline.clone())
    };

    if let Some(timeline) = active_tl {
        let _ = timeline.mark_as_read(ReceiptType::Read).await;
    }
    Ok(())
}

#[tauri::command]
pub async fn set_room_pinned(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    pinned: bool,
) -> Result<(), String> {
    let (client, bridge_cache, _) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    room.set_is_favourite(pinned, None)
        .await
        .map_err(|e| e.to_string())?;
    emit_rooms_snapshot(&app, &client, &bridge_cache).await;
    Ok(())
}

#[tauri::command]
pub async fn set_room_archived(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    archived: bool,
) -> Result<(), String> {
    let (client, bridge_cache, _) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    room.set_is_low_priority(archived, None)
        .await
        .map_err(|e| e.to_string())?;
    emit_rooms_snapshot(&app, &client, &bridge_cache).await;
    Ok(())
}

#[tauri::command]
pub async fn set_room_muted(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    muted: bool,
) -> Result<(), String> {
    let (client, bridge_cache, _) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    let notif = client.notification_settings().await;
    if muted {
        notif
            .set_room_notification_mode(room.room_id(), RoomNotificationMode::Mute)
            .await
            .map_err(|e| e.to_string())?;
    } else {
        notif
            .delete_user_defined_room_rules(room.room_id())
            .await
            .map_err(|e| e.to_string())?;
    }
    emit_rooms_snapshot(&app, &client, &bridge_cache).await;
    Ok(())
}

#[tauri::command]
pub async fn get_folders(state: State<'_, AppState>) -> Result<Vec<Folder>, String> {
    let (client, _, _) = active_handles(&state).await?;
    let event_type = GlobalAccountDataEventType::from(FOLDERS_EVENT_TYPE);
    let raw = match client.account().fetch_account_data(event_type.clone()).await {
        Ok(val) => val,
        Err(_) => client
            .account()
            .account_data_raw(event_type)
            .await
            .map_err(|e| e.to_string())?,
    };

    let Some(raw) = raw else {
        return Ok(Vec::new());
    };

    match serde_json::from_str::<FoldersAccountData>(raw.json().get()) {
        Ok(mut data) => {
            data.folders.sort_by_key(|f| f.position);
            Ok(data.folders)
        }
        Err(_) => Ok(Vec::new()),
    }
}

#[tauri::command]
pub async fn save_folders(state: State<'_, AppState>, folders: Vec<Folder>) -> Result<(), String> {
    let (client, _, _) = active_handles(&state).await?;
    let payload = FoldersAccountData {
        version: 1,
        folders,
    };
    let json = serde_json::to_string(&payload).map_err(|e| e.to_string())?;
    let raw_value = serde_json::value::RawValue::from_string(json).map_err(|e| e.to_string())?;
    let raw = Raw::<AnyGlobalAccountDataEventContent>::from_json(raw_value);
    client
        .account()
        .set_account_data_raw(GlobalAccountDataEventType::from(FOLDERS_EVENT_TYPE), raw)
        .await
        .map_err(|e| e.to_string())?;
    Ok(())
}
