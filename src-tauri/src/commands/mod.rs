pub mod provision;
pub use provision::*;

use std::{sync::Arc, time::Duration};

use matrix_sdk::{
    attachment::{AttachmentInfo, BaseAudioInfo, BaseFileInfo, BaseImageInfo, BaseVideoInfo},
    notification_settings::RoomNotificationMode,
    room::edit::EditedContent,
    ruma::{
        api::client::receipt::create_receipt::v3::ReceiptType,
        events::{
            room::message::{
                MessageType, RoomMessageEventContent, RoomMessageEventContentWithoutRelation,
                TextMessageEventContent,
            },
            AnyGlobalAccountDataEventContent, AnyMessageLikeEventContent,
            GlobalAccountDataEventType,
        },
        serde::Raw,
        OwnedEventId, OwnedRoomId, UInt,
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
        media::{fetch_media_bytes, percent_decode, MAX_UPLOAD_BYTES},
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

#[tauri::command]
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
    let base_dir = voice_tmp_dir(app)?
        .canonicalize()
        .map_err(|e| format!("voice dir error: {e}"))?;
    let candidate = std::path::PathBuf::from(file_path)
        .canonicalize()
        .map_err(|_| "recorded voice file not found".to_owned())?;
    if !candidate.starts_with(&base_dir) || !candidate.is_file() {
        return Err("invalid voice recording path".to_owned());
    }
    Ok(candidate)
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

fn infer_audio_mime(path: &std::path::Path) -> (mime::Mime, String) {
    let ext = path
        .extension()
        .and_then(|e| e.to_str())
        .map(str::to_ascii_lowercase)
        .unwrap_or_else(|| "wav".to_owned());
    let (mime_str, normalized_ext) = match ext.as_str() {
        "m4a" | "mp4" | "aac" => ("audio/mp4", "m4a"),
        "ogg" | "oga" | "opus" => ("audio/ogg", "ogg"),
        "mp3" => ("audio/mpeg", "mp3"),
        "webm" => ("audio/webm", "webm"),
        _ => ("audio/wav", "wav"),
    };
    let parsed = mime_str.parse().unwrap_or(mime::APPLICATION_OCTET_STREAM);
    let ts = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0);
    (parsed, format!("voice-{ts}.{normalized_ext}"))
}

fn extract_wav_waveform(bytes: &[u8], bars: usize) -> Option<Vec<f32>> {
    if bytes.len() < 44 || &bytes[0..4] != b"RIFF" || &bytes[8..12] != b"WAVE" || bars == 0 {
        return None;
    }
    let mut offset = 12usize;
    let mut audio_format = 0u16;
    let mut bits_per_sample = 0u16;
    let mut data_slice: Option<&[u8]> = None;
    while offset + 8 <= bytes.len() {
        let id = &bytes[offset..offset + 4];
        let size = u32::from_le_bytes(bytes[offset + 4..offset + 8].try_into().ok()?) as usize;
        offset += 8;
        let end = offset.saturating_add(size).min(bytes.len());
        if id == b"fmt " && end - offset >= 16 {
            audio_format = u16::from_le_bytes(bytes[offset..offset + 2].try_into().ok()?);
            bits_per_sample = u16::from_le_bytes(bytes[offset + 14..offset + 16].try_into().ok()?);
        } else if id == b"data" {
            data_slice = Some(&bytes[offset..end]);
            break;
        }
        offset = end + (size % 2);
    }
    let pcm = data_slice?;
    let mut amps: Vec<f32> = Vec::new();
    match (audio_format, bits_per_sample) {
        (1, 16) => {
            let step = ((pcm.len() / 2) / 1600).max(1);
            let mut i = 0;
            while i + 1 < pcm.len() {
                let s = i16::from_le_bytes([pcm[i], pcm[i + 1]]) as f32 / 32768.0;
                amps.push(s.abs());
                i += step * 2;
            }
        }
        (3, 32) => {
            let step = ((pcm.len() / 4) / 1600).max(1);
            let mut i = 0;
            while i + 3 < pcm.len() {
                let s = f32::from_le_bytes([pcm[i], pcm[i + 1], pcm[i + 2], pcm[i + 3]]);
                amps.push(s.abs().min(1.0));
                i += step * 4;
            }
        }
        _ => return None,
    }
    if amps.is_empty() {
        return None;
    }
    let peak = amps.iter().copied().fold(0.0f32, f32::max).max(0.01);
    let mut out = Vec::with_capacity(bars);
    for idx in 0..bars {
        let start = idx * amps.len() / bars;
        let end = (((idx + 1) * amps.len()) / bars).max(start + 1).min(amps.len());
        let bucket = amps[start..end].iter().copied().fold(0.0f32, f32::max);
        out.push((bucket / peak).clamp(0.04, 1.0));
    }
    Some(out)
}

#[tauri::command]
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

#[tauri::command]
pub async fn discard_voice_note(app: AppHandle, file_path: String) -> Result<(), String> {
    if let Ok(path) = resolve_voice_tmp_file(&app, &file_path) {
        let _ = std::fs::remove_file(path);
    }
    Ok(())
}

#[tauri::command]
pub async fn send_voice_note(
    app: AppHandle,
    state: State<'_, AppState>,
    room_id: String,
    file_path: String,
    duration_ms: u64,
    reply_to: Option<String>,
) -> Result<(), String> {
    let path = resolve_voice_tmp_file(&app, &file_path)?;
    let bytes = std::fs::read(&path).map_err(|e| format!("could not read voice recording: {e}"))?;
    let _ = std::fs::remove_file(&path);
    if bytes.is_empty() {
        return Err("voice recording is empty".to_owned());
    }
    if bytes.len() > MAX_UPLOAD_BYTES {
        return Err("voice recording exceeds the 24 MB homeserver limit".to_owned());
    }

    let (mime_type, filename) = infer_audio_mime(&path);
    let waveform = if mime_type.subtype().as_str() == "wav" {
        extract_wav_waveform(&bytes, 48)
    } else {
        None
    };
    let size = UInt::try_from(bytes.len() as u64).ok();
    let duration = (duration_ms > 0).then(|| Duration::from_millis(duration_ms));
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
            waveform,
        })),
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

#[tauri::command]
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

#[tauri::command]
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
