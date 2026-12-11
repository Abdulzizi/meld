pub mod engine;
pub use engine::*;
pub mod local;
pub mod provision;
pub use provision::*;

use std::{sync::Arc, time::Duration};

use matrix_sdk::{
    attachment::{AttachmentInfo, BaseAudioInfo, BaseFileInfo, BaseImageInfo, BaseVideoInfo},
    notification_settings::RoomNotificationMode,
    room::edit::EditedContent,
    ruma::{
        api::client::{
            receipt::create_receipt::v3::ReceiptType,
            search::search_events::v3::{
                self as search_v3, Categories, Criteria, OrderBy, SearchKeys,
            },
        },
        events::{
            room::message::{
                MessageType, RoomMessageEventContent, RoomMessageEventContentWithoutRelation,
                TextMessageEventContent,
            },
            AnyGlobalAccountDataEventContent, AnyMessageLikeEventContent,
            GlobalAccountDataEventType,
        },
        serde::Raw,
        OwnedEventId, OwnedRoomId, OwnedUserId, UInt,
    },
    store::RoomLoadSettings,
    Client, Room,
};
use matrix_sdk_ui::timeline::{
    AttachmentConfig, AttachmentSource, SendTarget, TimelineEventItemId,
};
use serde::{Deserialize, Serialize};
use tauri::{
    ipc::{InvokeBody, Request, Response},
    AppHandle, Emitter, Manager, State,
};
use tokio::sync::{Mutex, RwLock};

use crate::{
    core::{
        bridge::probe_room_capabilities,
        media::{fetch_media_bytes, percent_decode, MAX_UPLOAD_BYTES},
        session::{
            build_client, clear_persisted_data, clear_store_and_bridge_cache,
            load_persisted_session, save_persisted_session, session_path, store_path,
            to_session_dto, PersistedSession,
        },
        start_active_session,
        sync::collect_joined_summaries,
        timeline::{open_room_timeline, open_thread_timeline, ActiveThreadTimeline, ActiveTimeline},
        voice::encode_voice_file,
        AppState,
    },
    dto::{
        Folder, Network, RoomCapabilities, RoomSummary, SearchHit, SearchResponse, Session,
        TimelineItem,
    },
    provision::{self as prov_client, ProvisionAuth},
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

async fn active_thread_handle(
    state: &State<'_, AppState>,
) -> Result<(Client, Arc<Mutex<Option<ActiveThreadTimeline>>>), String> {
    let guard = state.active.lock().await;
    let active = guard
        .as_ref()
        .ok_or_else(|| "no active session".to_owned())?;
    Ok((active.client.clone(), active.active_thread.clone()))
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
    let prev = state.active.lock().await.take();
    if let Some(prev) = prev {
        let client = prev.shutdown().await;
        drop(client);
    }

    let data_dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    std::fs::create_dir_all(&data_dir).map_err(|e| e.to_string())?;
    let clear_dir = data_dir.clone();
    tokio::task::spawn_blocking(move || clear_store_and_bridge_cache(&clear_dir))
        .await
        .map_err(|e| e.to_string())??;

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
    let replaced = state.active.lock().await.replace(active);
    if let Some(replaced) = replaced {
        replaced.shutdown().await;
    }

    Ok(session_dto)
}

#[allow(dead_code)]
pub async fn logout(state: State<'_, AppState>) -> Result<(), String> {
    let taken = state.active.lock().await.take();
    if let Some(active) = taken {
        let client = active.shutdown().await;
        let _ = tokio::time::timeout(Duration::from_secs(10), client.matrix_auth().logout()).await;
        drop(client);
    }
    clear_persisted_data(&state.data_dir)?;
    Ok(())
}

#[allow(dead_code)]
pub async fn set_app_foreground(
    state: State<'_, AppState>,
    foreground: bool,
) -> Result<(), String> {
    let handles = state
        .active
        .lock()
        .await
        .as_ref()
        .map(|a| (a.sync_service.clone(), a.foreground.clone()));
    let Some((service, flag)) = handles else {
        return Ok(());
    };
    if foreground {
        flag.store(true, std::sync::atomic::Ordering::Relaxed);
        service.start().await;
    } else if cfg!(mobile) {
        flag.store(false, std::sync::atomic::Ordering::Relaxed);
        service.stop().await;
    }
    Ok(())
}

#[allow(dead_code)]
pub async fn restore_session(
    app: AppHandle,
    state: State<'_, AppState>,
) -> Result<Option<Session>, String> {
    if let Some(active) = state.active.lock().await.as_ref() {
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
    let mut guard = state.active.lock().await;
    if let Some(existing) = guard.as_ref() {
        let stored = existing.session.clone();
        drop(guard);
        active.shutdown().await;
        return Ok(Some(stored));
    }
    *guard = Some(active);

    Ok(Some(session_dto))
}

#[allow(dead_code)]
pub async fn rooms_snapshot(state: State<'_, AppState>) -> Result<Vec<RoomSummary>, String> {
    let (client, bridge_cache, _) = active_handles(&state).await?;
    Ok(collect_joined_summaries(&client, &bridge_cache).await)
}

#[allow(dead_code)]
pub async fn open_room(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    limit: Option<u16>,
) -> Result<Vec<TimelineItem>, String> {
    let (client, _, active_timeline) = active_handles(&state).await?;
    let (_, active_thread) = active_thread_handle(&state).await?;
    let room_gen = state
        .active
        .lock()
        .await
        .as_ref()
        .map(|a| a.room_gen.clone())
        .ok_or_else(|| "no active session".to_owned())?;
    let generation = room_gen.fetch_add(1, std::sync::atomic::Ordering::SeqCst) + 1;
    let room = resolve_room(&client, &room_id)?;

    {
        let mut thread_guard = active_thread.lock().await;
        if let Some(prev) = thread_guard.take() {
            prev.abort();
        }
    }

    {
        let mut tl_guard = active_timeline.lock().await;
        if let Some(prev) = tl_guard.take() {
            prev.abort();
        }
    }

    let (next_tl, items) = open_room_timeline(app, room, limit.unwrap_or(40)).await?;
    let mut tl_guard = active_timeline.lock().await;
    if room_gen.load(std::sync::atomic::Ordering::SeqCst) != generation {
        next_tl.abort();
        return Ok(items);
    }
    if let Some(prev) = tl_guard.replace(next_tl) {
        prev.abort();
    }

    Ok(items)
}

#[allow(dead_code)]
pub async fn open_thread(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    root_event_id: String,
    limit: Option<u16>,
) -> Result<Vec<TimelineItem>, String> {
    let (client, active_thread) = active_thread_handle(&state).await?;
    let thread_gen = state
        .active
        .lock()
        .await
        .as_ref()
        .map(|a| a.thread_gen.clone())
        .ok_or_else(|| "no active session".to_owned())?;
    let generation = thread_gen.fetch_add(1, std::sync::atomic::Ordering::SeqCst) + 1;
    let room = resolve_room(&client, &room_id)?;
    let parsed_root: OwnedEventId = root_event_id
        .parse()
        .map_err(|e| format!("invalid thread root event id: {e}"))?;

    {
        let mut guard = active_thread.lock().await;
        if let Some(prev) = guard.take() {
            prev.abort();
        }
    }

    let (next_thread, items) =
        open_thread_timeline(app, room, parsed_root, limit.unwrap_or(40)).await?;
    let mut guard = active_thread.lock().await;
    if thread_gen.load(std::sync::atomic::Ordering::SeqCst) != generation {
        next_thread.abort();
        return Ok(items);
    }
    if let Some(prev) = guard.replace(next_thread) {
        prev.abort();
    }

    Ok(items)
}

#[allow(dead_code)]
pub async fn close_thread(state: State<'_, AppState>) -> Result<(), String> {
    let Ok((_, active_thread)) = active_thread_handle(&state).await else {
        return Ok(());
    };
    let mut guard = active_thread.lock().await;
    if let Some(prev) = guard.take() {
        prev.abort();
    }
    Ok(())
}

#[allow(dead_code)]
pub async fn paginate_thread_back(
    state: State<'_, AppState>,
    room_id: String,
    root_event_id: String,
) -> Result<bool, String> {
    let (_, active_thread) = active_thread_handle(&state).await?;
    let timeline = {
        let guard = active_thread.lock().await;
        match guard.as_ref() {
            Some(active) if active.room_id == room_id && active.root_event_id == root_event_id => {
                active.timeline.clone()
            }
            _ => return Err("thread timeline is not open".to_owned()),
        }
    };

    timeline
        .paginate_backwards(40)
        .await
        .map_err(|e| e.to_string())
}

#[allow(dead_code)]
pub async fn send_thread_text(
    state: State<'_, AppState>,
    room_id: String,
    root_event_id: String,
    body: String,
    formatted_body: Option<String>,
) -> Result<(), String> {
    if body.trim().is_empty() {
        return Ok(());
    }
    let (_, active_thread) = active_thread_handle(&state).await?;
    let timeline = {
        let guard = active_thread.lock().await;
        match guard.as_ref() {
            Some(active) if active.room_id == room_id && active.root_event_id == root_event_id => {
                active.timeline.clone()
            }
            _ => return Err("thread timeline is not open".to_owned()),
        }
    };
    let msgtype = build_text_msgtype(body, formatted_body);
    let content = AnyMessageLikeEventContent::RoomMessage(RoomMessageEventContent::new(msgtype));
    timeline.send(content).await.map_err(|e| e.to_string())?;
    Ok(())
}

#[allow(dead_code)]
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

#[allow(dead_code)]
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

#[allow(dead_code)]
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

#[allow(dead_code)]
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

#[allow(dead_code)]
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

#[allow(dead_code)]
pub async fn fetch_media(
    state: State<'_, AppState>,
    source: String,
    mode: Option<String>,
    width: Option<u32>,
    height: Option<u32>,
    crop: Option<bool>,
) -> Result<Response, String> {
    let (client, _, _) = active_handles(&state).await?;
    let bytes = fetch_media_bytes(
        &client,
        &state.data_dir,
        &source,
        mode.as_deref().unwrap_or("file"),
        width,
        height,
        crop.unwrap_or(false),
    )
    .await?;
    Ok(Response::new(bytes))
}

fn header_str(request: &Request<'_>, name: &str) -> Option<String> {
    request
        .headers()
        .get(name)
        .and_then(|v| v.to_str().ok())
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_owned)
}

#[allow(dead_code)]
pub async fn send_media(state: State<'_, AppState>, request: Request<'_>) -> Result<(), String> {
    let bytes = match request.body() {
        InvokeBody::Raw(data) => data.clone(),
        InvokeBody::Json(_) => return Err("expected raw binary upload body".to_owned()),
    };

    if bytes.is_empty() {
        return Err("file is empty".to_owned());
    }
    if bytes.len() > MAX_UPLOAD_BYTES {
        return Err("File exceeds the 24 MB homeserver limit.".to_owned());
    }

    let room_id = header_str(&request, "x-room-id")
        .map(|s| percent_decode(&s))
        .ok_or_else(|| "missing room id".to_owned())?;
    let filename = header_str(&request, "x-filename")
        .map(|s| percent_decode(&s))
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "attachment".to_owned());
    let mime_raw = header_str(&request, "x-mime")
        .map(|s| percent_decode(&s))
        .unwrap_or_else(|| "application/octet-stream".to_owned());
    let mime_type: mime::Mime = mime_raw
        .parse()
        .unwrap_or(mime::APPLICATION_OCTET_STREAM);

    let caption = header_str(&request, "x-caption")
        .map(|s| percent_decode(&s))
        .filter(|s| !s.trim().is_empty());
    let formatted_caption = header_str(&request, "x-formatted-caption")
        .map(|s| percent_decode(&s))
        .filter(|s| !s.trim().is_empty());
    let reply_to = header_str(&request, "x-reply-to")
        .map(|s| percent_decode(&s))
        .filter(|s| !s.trim().is_empty());
    let width = header_str(&request, "x-width")
        .and_then(|s| s.parse::<u32>().ok())
        .map(UInt::from);
    let height = header_str(&request, "x-height")
        .and_then(|s| s.parse::<u32>().ok())
        .map(UInt::from);
    let duration = header_str(&request, "x-duration-ms")
        .and_then(|s| s.parse::<u64>().ok())
        .map(Duration::from_millis);
    let size = UInt::try_from(bytes.len() as u64).ok();

    let info = match mime_type.type_().as_str() {
        "image" => AttachmentInfo::Image(BaseImageInfo {
            height,
            width,
            size,
            blurhash: None,
            is_animated: Some(mime_type.subtype().as_str() == "gif"),
        }),
        "video" => AttachmentInfo::Video(BaseVideoInfo {
            duration,
            height,
            width,
            size,
            blurhash: None,
        }),
        "audio" => AttachmentInfo::Audio(BaseAudioInfo {
            duration,
            size,
            waveform: None,
        }),
        _ => AttachmentInfo::File(BaseFileInfo { size }),
    };

    let caption_content = caption.map(|cap| match formatted_caption {
        Some(html) => TextMessageEventContent::html(cap, html),
        None => TextMessageEventContent::plain(cap),
    });
    let in_reply_to = match reply_to {
        Some(reply_id) => Some(
            reply_id
                .parse::<OwnedEventId>()
                .map_err(|e| format!("invalid reply event id: {e}"))?,
        ),
        None => None,
    };

    let config = AttachmentConfig {
        info: Some(info),
        caption: caption_content,
        in_reply_to,
        ..Default::default()
    };

    let (_, _, active_timeline) = active_handles(&state).await?;
    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    timeline
        .send_attachment(AttachmentSource::Data { bytes, filename }, mime_type, config)
        .await
        .map_err(|e| e.to_string())?;

    Ok(())
}

fn voice_tmp_dir(app: &AppHandle) -> Result<std::path::PathBuf, String> {
    let dir = app
        .path()
        .app_data_dir()
        .map_err(|e| e.to_string())?
        .join("voice_tmp");
    std::fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    Ok(dir)
}

fn resolve_voice_tmp_file(app: &AppHandle, file_path: &str) -> Result<std::path::PathBuf, String> {
    let candidate = std::path::PathBuf::from(file_path)
        .canonicalize()
        .map_err(|_| "recorded voice file not found".to_owned())?;
    if !candidate.is_file() {
        return Err("invalid voice recording path".to_owned());
    }

    let voice_dir = voice_tmp_dir(app)?
        .canonicalize()
        .map_err(|e| format!("voice dir error: {e}"))?;
    if candidate.starts_with(&voice_dir) {
        return Ok(candidate);
    }

    if let Ok(cache_dir) = app.path().app_cache_dir()
        && let Ok(canon_cache) = cache_dir.canonicalize()
        && candidate.starts_with(&canon_cache)
        && candidate
            .file_name()
            .and_then(|n| n.to_str())
            .is_some_and(|n| n.starts_with("voice_"))
    {
        return Ok(candidate);
    }

    Err("invalid voice recording path".to_owned())
}

fn cleanup_stale_voice_files(dir: &std::path::Path) {
    let Ok(entries) = std::fs::read_dir(dir) else {
        return;
    };
    let max_age = Duration::from_secs(7200);
    for entry in entries.flatten() {
        let path = entry.path();
        if let Ok(meta) = entry.metadata()
            && meta.is_file()
            && let Ok(modified) = meta.modified()
            && modified.elapsed().is_ok_and(|age| age > max_age)
        {
            let _ = std::fs::remove_file(path);
        }
    }
}

#[allow(dead_code)]
pub async fn get_room_capabilities(
    state: State<'_, AppState>,
    room_id: String,
) -> Result<RoomCapabilities, String> {
    let (client, bridge_cache, _) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    let network = {
        let cache = bridge_cache.read().await;
        cache.get(&room_id).copied().unwrap_or(Network::Matrix)
    };
    Ok(probe_room_capabilities(&client, &room, network).await)
}

#[allow(dead_code)]
pub async fn prepare_voice_recording(app: AppHandle) -> Result<String, String> {
    let dir = voice_tmp_dir(&app)?;
    cleanup_stale_voice_files(&dir);
    let stamp = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_millis())
        .unwrap_or(0);
    let target = dir.join(format!("voice_{stamp}"));
    target
        .to_str()
        .map(str::to_owned)
        .ok_or_else(|| "invalid voice recording path".to_owned())
}

#[allow(dead_code)]
pub async fn discard_voice_note(app: AppHandle, file_path: String) -> Result<(), String> {
    if let Ok(path) = resolve_voice_tmp_file(&app, &file_path) {
        let _ = std::fs::remove_file(path);
    }
    Ok(())
}

#[allow(dead_code)]
pub async fn send_voice_note(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    file_path: String,
    duration_ms: u64,
    reply_to: Option<String>,
) -> Result<(), String> {
    let path = resolve_voice_tmp_file(&app, &file_path)?;
    let (client, bridge_cache, active_timeline) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    let network = {
        let cache = bridge_cache.read().await;
        cache.get(&room_id).copied().unwrap_or(Network::Matrix)
    };
    let caps = probe_room_capabilities(&client, &room, network).await;
    if !caps.can_send_voice {
        let _ = std::fs::remove_file(&path);
        return Err(caps
            .voice_unsupported_reason
            .unwrap_or_else(|| "Voice notes are not supported in this chat.".to_owned()));
    }

    let encode_path = path.clone();
    let encoded_res =
        tokio::task::spawn_blocking(move || encode_voice_file(&encode_path, duration_ms))
            .await
            .map_err(|e| format!("voice encoding task failed: {e}"))?;
    let _ = std::fs::remove_file(&path);
    let encoded = encoded_res?;

    if encoded.bytes.is_empty() {
        return Err("voice recording is empty".to_owned());
    }
    if encoded.bytes.len() > MAX_UPLOAD_BYTES {
        return Err("voice recording exceeds the 24 MB homeserver limit".to_owned());
    }

    let size = UInt::try_from(encoded.bytes.len() as u64).ok();
    let duration = (encoded.duration_ms > 0).then(|| Duration::from_millis(encoded.duration_ms));
    let in_reply_to = match reply_to.filter(|s| !s.trim().is_empty()) {
        Some(reply_id) => Some(
            reply_id
                .parse::<OwnedEventId>()
                .map_err(|e| format!("invalid reply event id: {e}"))?,
        ),
        None => None,
    };

    let config = AttachmentConfig {
        info: Some(AttachmentInfo::Voice(BaseAudioInfo {
            duration,
            size,
            waveform: encoded.waveform,
        })),
        in_reply_to,
        ..Default::default()
    };

    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    timeline
        .send_attachment(
            AttachmentSource::Data {
                bytes: encoded.bytes,
                filename: encoded.filename,
            },
            encoded.mime_type,
            config,
        )
        .await
        .map_err(|e| e.to_string())?;

    Ok(())
}

#[allow(dead_code)]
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

#[allow(dead_code)]
pub async fn set_typing(
    state: State<'_, AppState>,
    room_id: String,
    typing: bool,
) -> Result<(), String> {
    let (client, _, _) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    let _ = room.typing_notice(typing).await;
    Ok(())
}

#[allow(dead_code)]
pub async fn retry_send(
    state: State<'_, AppState>,
    room_id: String,
    local_echo_id: String,
) -> Result<bool, String> {
    let trimmed = local_echo_id.trim();
    if trimmed.is_empty() {
        return Err("missing local echo id".to_owned());
    }
    let (client, _, active_timeline) = active_handles(&state).await?;
    let room = resolve_room(&client, &room_id)?;
    client.send_queue().set_enabled(true).await;
    room.send_queue().set_enabled(true);
    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    let item_id = TimelineEventItemId::TransactionId(trimmed.to_owned().into());
    timeline
        .retry_send(&item_id, SendTarget::Event)
        .await
        .map_err(|e| e.to_string())
}

#[allow(dead_code)]
pub async fn cancel_send(
    state: State<'_, AppState>,
    room_id: String,
    local_echo_id: String,
) -> Result<bool, String> {
    let trimmed = local_echo_id.trim();
    if trimmed.is_empty() {
        return Err("missing local echo id".to_owned());
    }
    let (_, _, active_timeline) = active_handles(&state).await?;
    let timeline = require_active_timeline(&active_timeline, &room_id).await?;
    let item_id = TimelineEventItemId::TransactionId(trimmed.to_owned().into());
    timeline
        .abort_send(&item_id, SendTarget::Event)
        .await
        .map_err(|e| e.to_string())
}

#[allow(dead_code)]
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

#[allow(dead_code)]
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

#[allow(dead_code)]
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

#[allow(dead_code)]
pub async fn search_messages(
    state: State<'_, AppState>,
    query: String,
    network: Option<Network>,
    next_batch: Option<String>,
) -> Result<SearchResponse, String> {
    let trimmed = query.trim();
    if trimmed.is_empty() {
        return Ok(SearchResponse {
            hits: Vec::new(),
            next_batch: None,
        });
    }

    let (client, bridge_cache, _) = active_handles(&state).await?;

    let mut criteria = Criteria::new(trimmed.to_owned());
    criteria.keys = Some(vec![SearchKeys::ContentBody]);
    criteria.order_by = Some(OrderBy::Recent);
    criteria.filter.limit = Some(UInt::from(30u32));
    criteria.event_context.before_limit = UInt::from(0u32);
    criteria.event_context.after_limit = UInt::from(0u32);
    criteria.event_context.include_profile = false;

    if let Some(target_net) = network {
        let cache = bridge_cache.read().await;
        let matching_rooms: Vec<OwnedRoomId> = client
            .joined_rooms()
            .into_iter()
            .filter(|room| {
                let room_net = cache
                    .get(room.room_id().as_str())
                    .copied()
                    .unwrap_or(Network::Matrix);
                room_net == target_net
            })
            .map(|room| room.room_id().to_owned())
            .collect();
        drop(cache);

        if matching_rooms.is_empty() {
            return Ok(SearchResponse {
                hits: Vec::new(),
                next_batch: None,
            });
        }
        criteria.filter.rooms = Some(matching_rooms);
    }

    let mut categories = Categories::new();
    categories.room_events = Some(criteria);
    let mut request = search_v3::Request::new(categories);
    request.next_batch = next_batch.filter(|b| !b.trim().is_empty());

    let response = client.send(request).await.map_err(|e| e.to_string())?;
    let room_events = response.search_categories.room_events;
    let cache = bridge_cache.read().await;

    let mut hits = Vec::with_capacity(room_events.results.len());
    for entry in room_events.results {
        let Some(raw_ev) = entry.result else {
            continue;
        };
        let Ok(val) = serde_json::from_str::<serde_json::Value>(raw_ev.json().get()) else {
            continue;
        };
        let Some(room_id) = val.get("room_id").and_then(|v| v.as_str()) else {
            continue;
        };
        let Some(event_id) = val.get("event_id").and_then(|v| v.as_str()) else {
            continue;
        };
        let sender = val
            .get("sender")
            .and_then(|v| v.as_str())
            .unwrap_or_default()
            .to_owned();
        let ts = val
            .get("origin_server_ts")
            .and_then(|v| v.as_i64())
            .unwrap_or(0);
        let preview = val
            .get("content")
            .and_then(|c| c.get("body"))
            .and_then(|b| b.as_str())
            .unwrap_or("")
            .trim()
            .to_owned();
        if preview.is_empty() {
            continue;
        }

        let net = cache.get(room_id).copied().unwrap_or(Network::Matrix);
        if let Some(target_net) = network
            && net != target_net
        {
            continue;
        }

        let parsed_room_id = room_id.parse::<OwnedRoomId>().ok();
        let room = parsed_room_id.as_ref().and_then(|id| client.get_room(id));
        let room_name = match &room {
            Some(r) => match r.cached_display_name() {
                Some(d) => d.to_string(),
                None => r
                    .display_name()
                    .await
                    .map(|d| d.to_string())
                    .unwrap_or_else(|_| room_id.to_owned()),
            },
            None => room_id.to_owned(),
        };
        let room_avatar_url = room.as_ref().and_then(|r| r.avatar_url()).map(|u| u.to_string());
        let sender_name = match (&room, sender.parse::<OwnedUserId>().ok()) {
            (Some(r), Some(uid)) => r
                .get_member_no_sync(&uid)
                .await
                .ok()
                .flatten()
                .and_then(|m| m.display_name().map(str::to_owned)),
            _ => None,
        };

        hits.push(SearchHit {
            room_id: room_id.to_owned(),
            room_name,
            room_avatar_url,
            event_id: event_id.to_owned(),
            network: net,
            sender,
            sender_name,
            ts,
            preview,
            rank: entry.rank,
        });
    }

    Ok(SearchResponse {
        hits,
        next_batch: room_events.next_batch,
    })
}

fn normalize_telegram_channel_target(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err("Enter a Telegram channel @username or t.me link.".to_owned());
    }
    if trimmed.starts_with("https://t.me/")
        || trimmed.starts_with("http://t.me/")
        || trimmed.starts_with("https://telegram.me/")
        || trimmed.starts_with("http://telegram.me/")
        || trimmed.starts_with("tg://")
    {
        return Ok(trimmed.to_owned());
    }
    if trimmed.starts_with("t.me/") || trimmed.starts_with("telegram.me/") {
        return Ok(format!("https://{trimmed}"));
    }
    let handle = trimmed.strip_prefix('@').unwrap_or(trimmed);
    let valid_len = (4..=32).contains(&handle.len());
    let valid_chars = handle.chars().next().is_some_and(|c| c.is_ascii_alphabetic())
        && handle.chars().all(|c| c.is_ascii_alphanumeric() || c == '_')
        && !handle.ends_with('_');
    if valid_len && valid_chars {
        return Ok(format!("https://t.me/{handle}"));
    }
    Err("Enter a valid Telegram channel @username or t.me invite link.".to_owned())
}

async fn resolve_telegram_bot_room(state: &State<'_, AppState>) -> Result<Room, String> {
    let (client, auth) = {
        let guard = state.active.lock().await;
        let active = guard
            .as_ref()
            .ok_or_else(|| "no active session".to_owned())?;
        let access_token = active
            .client
            .access_token()
            .ok_or_else(|| "missing matrix access token".to_owned())?;
        (
            active.client.clone(),
            ProvisionAuth {
                homeserver_url: active.session.homeserver_url.clone(),
                user_id: active.session.user_id.clone(),
                access_token,
            },
        )
    };

    let bot_mxid = match prov_client::whoami(&state.http, &auth, Network::Telegram).await {
        Ok(info) if info.bridge_bot.as_deref().is_some_and(|b| !b.trim().is_empty()) => {
            info.bridge_bot.unwrap()
        }
        _ => {
            let server = auth
                .user_id
                .split_once(':')
                .map(|(_, s)| s)
                .ok_or_else(|| "could not determine homeserver name".to_owned())?;
            format!("@telegrambot:{server}")
        }
    };

    let bot_user_id: OwnedUserId = bot_mxid
        .parse()
        .map_err(|e| format!("invalid telegram bridge bot user id: {e}"))?;

    if let Some(existing) = client.get_dm_room(&bot_user_id) {
        return Ok(existing);
    }

    client
        .create_dm(&bot_user_id)
        .await
        .map_err(|e| format!("could not open Telegram bridge bot room: {e}"))
}

#[allow(dead_code)]
pub async fn telegram_channel_opt_in(
    state: State<'_, AppState>,
    target: String,
) -> Result<String, String> {
    let link = normalize_telegram_channel_target(&target)?;
    let room = resolve_telegram_bot_room(&state).await?;
    let content = AnyMessageLikeEventContent::RoomMessage(RoomMessageEventContent::text_plain(
        format!("join {link}"),
    ));
    room.send(content)
        .await
        .map_err(|e| format!("could not send join request to Telegram bridge: {e}"))?;
    Ok(format!(
        "Join request sent to the Telegram bridge for {link}. It will appear in your chats once bridged."
    ))
}

#[allow(dead_code)]
pub async fn telegram_sync_chats(state: State<'_, AppState>) -> Result<String, String> {
    let room = resolve_telegram_bot_room(&state).await?;
    let content = AnyMessageLikeEventContent::RoomMessage(RoomMessageEventContent::text_plain(
        "sync-chats",
    ));
    room.send(content)
        .await
        .map_err(|e| format!("could not request Telegram chat sync: {e}"))?;
    Ok("Sync request sent to the Telegram bridge.".to_owned())
}

#[allow(dead_code)]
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

#[allow(dead_code)]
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
