pub mod engine;
pub use engine::*;

use std::{
    path::{Path, PathBuf},
    sync::atomic::Ordering,
    time::{Duration, SystemTime, UNIX_EPOCH},
};

use percent_encoding::percent_decode_str;
use serde_json::json;
use tauri::{
    ipc::{InvokeBody, Request, Response},
    AppHandle, Emitter, Manager, State,
};
use tauri_plugin_autostart::ManagerExt;

use crate::{
    dto::{
        ChatMember, Folder, MentionInput, Network, RoomSummary, SearchResponse,
        Session, TimelineItem, TimelineUpdateEvent,
    },
    engine as core_engine,
    local::{
        cleanup_stale_files, ensure_private_dir, extract_id_bounds, load_folders,
        mapper::{
            decode_media_source, map_message, map_search_hit, EngineAccount, EngineChat,
            EngineMediaPath, EngineMessage, EngineSearchHit, MediaSourceTarget,
        },
        persist_folders, query_chats, query_room_messages, upload_tmp_dir, write_private_file,
        LocalState, OpenRoomState,
    },
    voice::encode_voice_file,
};

const MAX_UPLOAD_BYTES: usize = 64 * 1024 * 1024;
const MAX_INLINE_MEDIA_BYTES: u64 = 64 * 1024 * 1024;

#[tauri::command]
pub fn ping() -> &'static str {
    "ok"
}

fn is_openable_url(url: &str) -> bool {
    if url.bytes().any(|b| b < 0x20 || b == 0x7f) {
        return false;
    }
    let lower = url.to_ascii_lowercase();
    ["https://", "http://", "mailto:"]
        .iter()
        .find_map(|scheme| lower.strip_prefix(scheme))
        .is_some_and(|rest| !rest.trim().is_empty())
}

#[tauri::command]
pub async fn open_external(url: String) -> Result<(), String> {
    if !is_openable_url(&url) {
        return Err("unsupported link".into());
    }
    tokio::task::spawn_blocking(move || {
        std::process::Command::new("/usr/bin/open")
            .arg(&url)
            .status()
            .map_err(|e| e.to_string())
            .and_then(|status| {
                if status.success() {
                    Ok(())
                } else {
                    Err(format!("open exited with {status}"))
                }
            })
    })
    .await
    .map_err(|e| format!("open task failed: {e}"))?
}

#[tauri::command]
pub async fn set_app_foreground(foreground: bool) -> Result<(), String> {
    if foreground {
        let _ = core_engine::command_async(json!({ "cmd": "status" })).await;
    }
    Ok(())
}

#[tauri::command]
pub async fn restore_session(
    app: AppHandle,
    state: State<'_, LocalState>,
) -> Result<Option<Session>, String> {
    let data = core_engine::query_async(json!({ "q": "accounts" })).await?;
    let accounts: Vec<EngineAccount> = if data.is_null() {
        Vec::new()
    } else {
        serde_json::from_value(data).map_err(|e| format!("invalid accounts payload: {e}"))?
    };

    {
        let mut conn = state.conn_state.lock().await;
        for acc in &accounts {
            if acc.network.eq_ignore_ascii_case("whatsapp") {
                conn.wa.insert(acc.account.clone(), acc.state.clone());
            } else if acc.network.eq_ignore_ascii_case("telegram") {
                conn.tg_state = acc.state.clone();
            }
        }
    }

    let sync_ev = state.sync_state_event().await;
    let _ = app.emit("sync_state", sync_ev);

    let linked = accounts.iter().any(|a| {
        !matches!(
            a.state.as_str(),
            "" | "logged_out" | "pairing" | "wait_code" | "wait_password"
        )
    });

    if linked {
        Ok(Some(Session { active: true }))
    } else {
        Ok(None)
    }
}

#[tauri::command]
pub async fn logout(app: AppHandle, state: State<'_, LocalState>) -> Result<(), String> {
    core_engine::command_async(json!({ "cmd": "wa_logout" })).await?;
    core_engine::command_async(json!({ "cmd": "tg_logout" })).await?;

    let deadline = tokio::time::Instant::now() + Duration::from_secs(6);
    loop {
        let Ok(data) = core_engine::query_async(json!({ "q": "accounts" })).await else {
            break;
        };
        let accounts: Vec<EngineAccount> = serde_json::from_value(data).unwrap_or_default();
        let all_logged_out = accounts
            .iter()
            .all(|a| matches!(a.state.as_str(), "" | "logged_out"));
        if all_logged_out || tokio::time::Instant::now() >= deadline {
            break;
        }
        tokio::time::sleep(Duration::from_millis(75)).await;
    }

    {
        let mut guard = state.open_room.lock().await;
        *guard = None;
    }
    state.room_gen.fetch_add(1, Ordering::SeqCst);
    {
        let mut cache = state.avatar_cache.write().await;
        cache.clear();
    }
    {
        let mut conn = state.conn_state.lock().await;
        conn.wa.clear();
        conn.tg_state = "logged_out".to_owned();
        conn.last_error = None;
    }
    let sync_ev = state.sync_state_event().await;
    let _ = app.emit("sync_state", sync_ev);
    crate::update_unread_badge(&app, &[]);
    Ok(())
}

#[tauri::command]
pub async fn rooms_snapshot(
    app: AppHandle,
    state: State<'_, LocalState>,
) -> Result<Vec<RoomSummary>, String> {
    let summaries = query_chats(&state).await?;
    crate::update_unread_badge(&app, &summaries);
    Ok(summaries)
}

#[tauri::command]
pub async fn open_room(
    state: State<'_, LocalState>,
    room_id: String,
    limit: Option<u16>,
) -> Result<Vec<TimelineItem>, String> {
    let initial_limit = usize::from(limit.unwrap_or(40)).max(1);
    let generation = state.room_gen.fetch_add(1, Ordering::SeqCst) + 1;

    {
        let mut guard = state.open_room.lock().await;
        *guard = Some(OpenRoomState {
            room_id: room_id.clone(),
            oldest_raw_id: None,
            latest: None,
            anchored: false,
            generation,
        });
    }

    let msgs = query_room_messages(&room_id, None, initial_limit).await?;
    let (oldest, latest) = extract_id_bounds(&msgs);

    {
        let mut guard = state.open_room.lock().await;
        if let Some(open) = guard.as_mut()
            && open.room_id == room_id
            && open.generation == generation
        {
            open.oldest_raw_id = oldest;
            open.latest = latest;
        }
    }

    Ok(msgs.into_iter().map(map_message).collect())
}

#[tauri::command]
pub async fn open_room_around(
    state: State<'_, LocalState>,
    room_id: String,
    event_id: String,
    limit: Option<u16>,
) -> Result<Vec<TimelineItem>, String> {
    let event_id = event_id.trim();
    if event_id.is_empty() {
        return Err("missing event id".to_owned());
    }
    let initial_limit = usize::from(limit.unwrap_or(40)).max(1);
    let generation = state.room_gen.fetch_add(1, Ordering::SeqCst) + 1;

    {
        let mut guard = state.open_room.lock().await;
        *guard = Some(OpenRoomState {
            room_id: room_id.clone(),
            oldest_raw_id: None,
            latest: None,
            anchored: true,
            generation,
        });
    }

    let msgs = crate::local::query_room_messages_around(&room_id, event_id, initial_limit).await?;
    let (oldest, _) = extract_id_bounds(&msgs);

    {
        let mut guard = state.open_room.lock().await;
        if let Some(open) = guard.as_mut()
            && open.room_id == room_id
            && open.generation == generation
        {
            open.oldest_raw_id = oldest;
        }
    }

    Ok(msgs.into_iter().map(map_message).collect())
}

fn peek_limit(limit: Option<u16>) -> usize {
    usize::from(limit.unwrap_or(20)).max(1)
}

#[tauri::command]
pub async fn peek_room(room_id: String, limit: Option<u16>) -> Result<Vec<TimelineItem>, String> {
    let msgs = query_room_messages(&room_id, None, peek_limit(limit)).await?;
    Ok(msgs.into_iter().map(map_message).collect())
}

async fn emit_older_page(
    app: &AppHandle,
    state: &LocalState,
    room_id: &str,
    generation: u64,
    msgs: Vec<EngineMessage>,
) {
    let (oldest, _) = extract_id_bounds(&msgs);
    let should_emit = {
        let mut guard = state.open_room.lock().await;
        if let Some(open) = guard.as_mut()
            && open.room_id == room_id
            && open.generation == generation
        {
            if oldest.is_some() {
                open.oldest_raw_id = oldest;
            }
            true
        } else {
            false
        }
    };
    if should_emit {
        let items = msgs.into_iter().map(map_message).collect();
        let _ = app.emit(
            "timeline_items",
            TimelineUpdateEvent {
                room_id: room_id.to_owned(),
                items,
                removed: Vec::new(),
                prepend: true,
            },
        );
    }
}

#[tauri::command]
pub async fn paginate_back(
    app: AppHandle,
    state: State<'_, LocalState>,
    room_id: String,
) -> Result<bool, String> {
    let (oldest_raw_id, generation, anchored) = {
        let guard = state.open_room.lock().await;
        match guard.as_ref() {
            Some(open) if open.room_id == room_id => {
                (open.oldest_raw_id.clone(), open.generation, open.anchored)
            }
            _ => return Err("room timeline is not open".to_owned()),
        }
    };
    if anchored {
        return Ok(true);
    }

    let older = query_room_messages(&room_id, oldest_raw_id.as_deref(), 40).await?;
    if !older.is_empty() {
        emit_older_page(&app, &state, &room_id, generation, older).await;
        return Ok(false);
    }

    let mut seq_rx = state.messages_seq.subscribe();
    let mut cmd = json!({
        "cmd": "load_history",
        "chat_id": room_id,
    });
    if let Some(ref bid) = oldest_raw_id {
        cmd["before_id"] = json!(bid);
    }

    core_engine::command_async(cmd).await?;

    let deadline = tokio::time::Instant::now() + Duration::from_millis(2500);
    loop {
        let now = tokio::time::Instant::now();
        if now >= deadline {
            break;
        }
        let remaining = deadline - now;
        if tokio::time::timeout(remaining, seq_rx.changed())
            .await
            .is_err()
        {
            break;
        }
        let check = query_room_messages(&room_id, oldest_raw_id.as_deref(), 40).await?;
        if !check.is_empty() {
            emit_older_page(&app, &state, &room_id, generation, check).await;
            return Ok(false);
        }
    }

    let after_wait = query_room_messages(&room_id, oldest_raw_id.as_deref(), 40).await?;
    if !after_wait.is_empty() {
        emit_older_page(&app, &state, &room_id, generation, after_wait).await;
        Ok(false)
    } else {
        Ok(true)
    }
}

#[tauri::command]
pub async fn get_chat_members(room_id: String) -> Result<Vec<ChatMember>, String> {
    let data = core_engine::query_async(json!({
        "q": "members",
        "chat_id": room_id,
    }))
    .await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid members payload: {e}"))
}

#[tauri::command]
pub async fn send_text(
    state: State<'_, LocalState>,
    room_id: String,
    body: String,
    reply_to: Option<String>,
    mentions: Option<Vec<MentionInput>>,
) -> Result<(), String> {
    if body.trim().is_empty() {
        return Ok(());
    }
    let client_id = state.next_client_id();
    let mut cmd = json!({
        "cmd": "send",
        "chat_id": room_id,
        "text": body,
        "client_id": client_id,
    });
    if let Some(reply_id) = reply_to.filter(|s| !s.trim().is_empty()) {
        cmd["reply_to"] = json!(reply_id.trim());
    }
    if let Some(list) = mentions.filter(|m| !m.is_empty()) {
        cmd["mentions"] = json!(list);
    }
    core_engine::command_async(cmd).await
}

#[tauri::command]
pub async fn send_reaction(
    room_id: String,
    event_id: String,
    key: String,
) -> Result<bool, String> {
    if key.trim().is_empty() {
        return Err("reaction key cannot be empty".to_owned());
    }
    let raw_id = event_id.trim().to_owned();
    let data = core_engine::query_async(json!({
        "q": "message",
        "chat_id": room_id,
        "id": raw_id,
    }))
    .await?;
    let msg: EngineMessage =
        serde_json::from_value(data).map_err(|e| format!("invalid message payload: {e}"))?;
    let already_mine = msg.reactions.iter().any(|r| r.key == key && r.mine);
    let next_key = if already_mine { "" } else { key.as_str() };

    core_engine::command_async(json!({
        "cmd": "react",
        "chat_id": room_id,
        "id": raw_id,
        "key": next_key,
    }))
    .await?;

    Ok(!already_mine)
}

#[tauri::command]
pub async fn edit_message(
    room_id: String,
    event_id: String,
    body: String,
) -> Result<(), String> {
    if body.trim().is_empty() {
        return Err("message body cannot be empty".to_owned());
    }
    let raw_id = event_id.trim();
    core_engine::command_async(json!({
        "cmd": "edit",
        "chat_id": room_id,
        "id": raw_id,
        "text": body,
    }))
    .await
}

#[tauri::command]
pub async fn delete_message(room_id: String, event_id: String) -> Result<(), String> {
    let raw_id = event_id.trim();
    core_engine::command_async(json!({
        "cmd": "delete",
        "chat_id": room_id,
        "id": raw_id,
    }))
    .await
}

async fn query_media_file(
    data_dir: &Path,
    q: serde_json::Value,
    max_bytes: Option<u64>,
) -> Result<Vec<u8>, String> {
    let data = core_engine::query_async(q).await?;
    let info: EngineMediaPath =
        serde_json::from_value(data).map_err(|e| format!("invalid media payload: {e}"))?;
    if info.path.trim().is_empty() {
        return Err("media not available".to_owned());
    }
    let canonical = std::fs::canonicalize(&info.path)
        .map_err(|e| format!("invalid media path: {e}"))?;
    let engine_dir = data_dir.join("engine");
    let mut allowed = Vec::new();
    for subdir in ["media", "avatars"] {
        if let Ok(root) = std::fs::canonicalize(engine_dir.join(subdir)) {
            allowed.push(root);
        }
    }
    if !allowed.iter().any(|root| canonical.starts_with(root)) {
        return Err("media path outside allowed directories".to_owned());
    }
    if let Some(limit) = max_bytes {
        let size = tokio::fs::metadata(&canonical)
            .await
            .map(|meta| meta.len())
            .unwrap_or(0);
        if size > limit {
            return Err(format!("media_too_large: {size}"));
        }
    }
    let bytes = tokio::fs::read(&canonical)
        .await
        .map_err(|e| format!("failed to read media file: {e}"))?;
    if bytes.is_empty() {
        return Err("media file is empty".to_owned());
    }
    Ok(bytes)
}

async fn fetch_media_bytes(
    data_dir: &Path,
    source: &str,
    mode: Option<&str>,
) -> Result<Vec<u8>, String> {
    match decode_media_source(source)? {
        MediaSourceTarget::Avatar { chat_id } => {
            query_media_file(
                data_dir,
                json!({
                    "q": "avatar",
                    "chat_id": chat_id,
                }),
                None,
            )
            .await
        }
        MediaSourceTarget::Thumb { chat_id, msg_id } => {
            query_media_file(
                data_dir,
                json!({
                    "q": "media",
                    "chat_id": chat_id,
                    "id": msg_id,
                    "thumbnail": true,
                }),
                None,
            )
            .await
        }
        MediaSourceTarget::Media { chat_id, msg_id } => {
            if mode == Some("thumbnail") {
                match query_media_file(
                    data_dir,
                    json!({
                        "q": "media",
                        "chat_id": chat_id,
                        "id": msg_id,
                        "thumbnail": true,
                    }),
                    None,
                )
                .await
                {
                    Ok(data) => Ok(data),
                    Err(_) => {
                        query_media_file(
                            data_dir,
                            json!({
                                "q": "media",
                                "chat_id": chat_id,
                                "id": msg_id,
                                "thumbnail": false,
                            }),
                            Some(MAX_INLINE_MEDIA_BYTES),
                        )
                        .await
                    }
                }
            } else {
                query_media_file(
                    data_dir,
                    json!({
                        "q": "media",
                        "chat_id": chat_id,
                        "id": msg_id,
                        "thumbnail": false,
                    }),
                    Some(MAX_INLINE_MEDIA_BYTES),
                )
                .await
            }
        }
    }
}

#[tauri::command]
pub async fn fetch_media(
    state: State<'_, LocalState>,
    source: String,
    mode: Option<String>,
) -> Result<Response, String> {
    let bytes = fetch_media_bytes(&state.data_dir, &source, mode.as_deref()).await?;
    Ok(Response::new(bytes))
}

fn unique_download_path(dir: &Path, filename: &str) -> PathBuf {
    let candidate = dir.join(filename);
    if !candidate.exists() {
        return candidate;
    }
    let path = Path::new(filename);
    let stem = path
        .file_stem()
        .and_then(|s| s.to_str())
        .filter(|s| !s.is_empty())
        .unwrap_or("attachment");
    let ext = path
        .extension()
        .and_then(|e| e.to_str())
        .filter(|e| !e.is_empty());
    let mut index = 1usize;
    loop {
        let next_name = match ext {
            Some(ext) => format!("{stem} ({index}).{ext}"),
            None => format!("{stem} ({index})"),
        };
        let next = dir.join(next_name);
        if !next.exists() {
            return next;
        }
        index += 1;
    }
}

#[tauri::command]
pub async fn save_media(
    app: AppHandle,
    state: State<'_, LocalState>,
    source: String,
    filename: String,
) -> Result<String, String> {
    let bytes = fetch_media_bytes(&state.data_dir, &source, None).await?;
    let downloads = app
        .path()
        .download_dir()
        .map_err(|e| format!("download directory unavailable: {e}"))?;
    std::fs::create_dir_all(&downloads).map_err(|e| e.to_string())?;
    let clean = sanitize_filename(&filename);
    let dest = unique_download_path(&downloads, &clean);
    tokio::fs::write(&dest, bytes)
        .await
        .map_err(|e| format!("write media: {e}"))?;
    Ok(dest.to_string_lossy().into_owned())
}

#[tauri::command]
pub async fn reveal_in_finder(app: AppHandle, path: String) -> Result<(), String> {
    let canonical = std::fs::canonicalize(&path).map_err(|e| format!("invalid path: {e}"))?;
    let mut allowed = Vec::new();
    if let Ok(dir) = app.path().download_dir()
        && let Ok(c) = std::fs::canonicalize(dir)
    {
        allowed.push(c);
    }
    if let Ok(dir) = app.path().app_data_dir()
        && let Ok(c) = std::fs::canonicalize(dir)
    {
        allowed.push(c);
    }
    if !allowed.iter().any(|root| canonical.starts_with(root)) {
        return Err("path outside allowed directories".to_owned());
    }
    tokio::task::spawn_blocking(move || {
        let status = std::process::Command::new("/usr/bin/open")
            .arg("-R")
            .arg(&canonical)
            .status()
            .map_err(|e| format!("open failed: {e}"))?;
        if !status.success() {
            return Err("open exited with non-zero status".to_owned());
        }
        Ok(())
    })
    .await
    .map_err(|e| format!("reveal task failed: {e}"))?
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

fn decode_header(value: &str) -> String {
    percent_decode_str(value).decode_utf8_lossy().into_owned()
}

fn sanitize_filename(name: &str) -> String {
    let base = Path::new(name)
        .file_name()
        .and_then(|n| n.to_str())
        .unwrap_or("attachment");
    let cleaned: String = base
        .chars()
        .map(|c| {
            if c.is_ascii_alphanumeric() || matches!(c, '.' | '-' | '_') {
                c
            } else {
                '_'
            }
        })
        .collect();
    let trimmed = cleaned.trim_start_matches('.');
    if trimmed.trim_matches('.').is_empty() {
        "attachment".to_owned()
    } else {
        trimmed.to_owned()
    }
}

#[tauri::command]
pub async fn send_media(
    state: State<'_, LocalState>,
    request: Request<'_>,
) -> Result<(), String> {
    let bytes = match request.body() {
        InvokeBody::Raw(data) => data.clone(),
        InvokeBody::Json(_) => return Err("expected raw binary upload body".to_owned()),
    };

    if bytes.is_empty() {
        return Err("file is empty".to_owned());
    }
    if bytes.len() > MAX_UPLOAD_BYTES {
        return Err("File exceeds the 64 MB limit.".to_owned());
    }

    let room_id = header_str(&request, "x-room-id")
        .map(|s| decode_header(&s))
        .ok_or_else(|| "missing room id".to_owned())?;
    let filename = header_str(&request, "x-filename")
        .map(|s| decode_header(&s))
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "attachment".to_owned());
    let mime_raw = header_str(&request, "x-mime")
        .map(|s| decode_header(&s))
        .unwrap_or_else(|| "application/octet-stream".to_owned());
    let caption = header_str(&request, "x-caption")
        .map(|s| decode_header(&s))
        .filter(|s| !s.trim().is_empty());
    let reply_to = header_str(&request, "x-reply-to")
        .map(|s| decode_header(&s))
        .filter(|s| !s.trim().is_empty());
    let duration_ms = header_str(&request, "x-duration-ms").and_then(|s| s.parse::<u64>().ok());

    let client_id = state.next_client_id();
    let dir = upload_tmp_dir(&state.data_dir)?;
    cleanup_stale_files(&dir);
    let safe_name = sanitize_filename(&filename);
    let file_path = dir.join(format!("{client_id}_{safe_name}"));
    let write_path = file_path.clone();
    tokio::task::spawn_blocking(move || write_private_file(&write_path, &bytes))
        .await
        .map_err(|e| format!("failed to stage upload: {e}"))?
        .map_err(|e| format!("failed to stage upload: {e}"))?;

    let mut cmd = json!({
        "cmd": "send_media",
        "chat_id": room_id,
        "path": file_path.to_string_lossy(),
        "filename": filename,
        "mime": mime_raw,
        "client_id": client_id,
    });
    if let Some(cap) = caption {
        cmd["caption"] = json!(cap);
    }
    if let Some(dur) = duration_ms.filter(|d| *d > 0) {
        cmd["duration_ms"] = json!(dur);
    }
    if let Some(reply_id) = reply_to {
        cmd["reply_to"] = json!(reply_id.trim());
    }

    core_engine::command_async(cmd).await
}

fn voice_tmp_dir(app: &AppHandle) -> Result<PathBuf, String> {
    let dir = app
        .path()
        .app_data_dir()
        .map_err(|e| e.to_string())?
        .join("voice_tmp");
    ensure_private_dir(&dir)?;
    Ok(dir)
}

fn resolve_voice_tmp_file(app: &AppHandle, file_path: &str) -> Result<PathBuf, String> {
    let candidate = PathBuf::from(file_path)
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

#[tauri::command]
pub async fn prepare_voice_recording(app: AppHandle) -> Result<String, String> {
    let dir = voice_tmp_dir(&app)?;
    cleanup_stale_files(&dir);
    let stamp = SystemTime::now()
        .duration_since(UNIX_EPOCH)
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
    state: State<'_, LocalState>,
    room_id: String,
    file_path: String,
    duration_ms: u64,
    reply_to: Option<String>,
) -> Result<(), String> {
    let path = resolve_voice_tmp_file(&app, &file_path)?;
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
        return Err("voice recording exceeds the 64 MB limit".to_owned());
    }

    let client_id = state.next_client_id();
    let dir = upload_tmp_dir(&state.data_dir)?;
    cleanup_stale_files(&dir);
    let ogg_path = dir.join(format!("{client_id}.ogg"));
    let write_path = ogg_path.clone();
    let encoded_bytes = encoded.bytes;
    tokio::task::spawn_blocking(move || write_private_file(&write_path, &encoded_bytes))
        .await
        .map_err(|e| format!("failed to stage voice note: {e}"))?
        .map_err(|e| format!("failed to stage voice note: {e}"))?;

    let mut cmd = json!({
        "cmd": "send_media",
        "chat_id": room_id,
        "path": ogg_path.to_string_lossy(),
        "mime": encoded.mime_type,
        "voice": true,
        "duration_ms": encoded.duration_ms,
        "client_id": client_id,
    });
    if let Some(reply_id) = reply_to.filter(|s| !s.trim().is_empty()) {
        cmd["reply_to"] = json!(reply_id.trim());
    }

    core_engine::command_async(cmd).await
}

#[tauri::command]
pub async fn mark_read(state: State<'_, LocalState>, room_id: String) -> Result<(), String> {
    let cached_id = {
        let guard = state.open_room.lock().await;
        guard
            .as_ref()
            .filter(|o| o.room_id == room_id)
            .and_then(|o| o.latest.as_ref().map(|(id, _)| id.clone()))
    };

    let msg_id = match cached_id {
        Some(id) if !id.trim().is_empty() => id,
        _ => {
            let data = core_engine::query_async(json!({
                "q": "chat",
                "chat_id": room_id,
            }))
            .await?;
            let chat: EngineChat =
                serde_json::from_value(data).map_err(|e| format!("invalid chat payload: {e}"))?;
            chat.last_message_id
        }
    };

    if msg_id.trim().is_empty() {
        return Ok(());
    }

    core_engine::command_async(json!({
        "cmd": "mark_read",
        "chat_id": room_id,
        "id": msg_id.trim(),
    }))
    .await
}

#[tauri::command]
pub async fn set_typing(room_id: String, typing: bool) -> Result<(), String> {
    core_engine::command_async(json!({
        "cmd": "typing",
        "chat_id": room_id,
        "active": typing,
    }))
    .await
}

#[tauri::command]
pub async fn retry_send(room_id: String, local_echo_id: String) -> Result<bool, String> {
    let trimmed = local_echo_id.trim();
    if trimmed.is_empty() {
        return Err("missing local echo id".to_owned());
    }
    core_engine::command_async(json!({
        "cmd": "retry",
        "chat_id": room_id,
        "client_id": trimmed,
    }))
    .await?;
    Ok(true)
}

#[tauri::command]
pub async fn cancel_send(room_id: String, local_echo_id: String) -> Result<bool, String> {
    let trimmed = local_echo_id.trim();
    if trimmed.is_empty() {
        return Err("missing local echo id".to_owned());
    }
    core_engine::command_async(json!({
        "cmd": "cancel",
        "chat_id": room_id,
        "client_id": trimmed,
    }))
    .await?;
    Ok(true)
}

#[tauri::command]
pub async fn set_room_pinned(room_id: String, pinned: bool) -> Result<(), String> {
    core_engine::command_async(json!({
        "cmd": "set_chat",
        "chat_id": room_id,
        "pinned": pinned,
    }))
    .await
}

#[tauri::command]
pub async fn set_room_archived(room_id: String, archived: bool) -> Result<(), String> {
    core_engine::command_async(json!({
        "cmd": "set_chat",
        "chat_id": room_id,
        "archived": archived,
    }))
    .await
}

#[tauri::command]
pub async fn set_room_muted(room_id: String, muted: bool) -> Result<(), String> {
    core_engine::command_async(json!({
        "cmd": "set_chat",
        "chat_id": room_id,
        "muted": muted,
    }))
    .await
}

#[tauri::command]
pub async fn search_messages(
    state: State<'_, LocalState>,
    query: String,
    network: Option<Network>,
    room_id: Option<String>,
    next_batch: Option<String>,
) -> Result<SearchResponse, String> {
    let trimmed = query.trim();
    if trimmed.is_empty() {
        return Ok(SearchResponse {
            hits: Vec::new(),
            next_batch: None,
        });
    }

    let offset = next_batch
        .as_deref()
        .and_then(|v| v.parse::<usize>().ok())
        .unwrap_or(0);
    let mut payload = json!({
        "q": "search",
        "text": trimmed,
        "limit": 51,
        "offset": offset,
    });
    if let Some(target) = network {
        payload["network"] = json!(target);
    }
    if let Some(room) = room_id.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
        payload["chat_id"] = json!(room);
    }
    let data = core_engine::query_async(payload).await?;

    let mut raw_hits: Vec<EngineSearchHit> = if data.is_null() {
        Vec::new()
    } else {
        serde_json::from_value(data).map_err(|e| format!("invalid search payload: {e}"))?
    };

    let has_more = raw_hits.len() > 50;
    if has_more {
        raw_hits.truncate(50);
    }

    let avatar_cache = state.avatar_cache.read().await;
    let hits = raw_hits
        .into_iter()
        .map(|h| {
            let has_avatar = avatar_cache.get(&h.chat_id).copied();
            map_search_hit(h, has_avatar)
        })
        .filter(|hit| network.is_none_or(|target| hit.network == target))
        .collect();

    Ok(SearchResponse {
        hits,
        next_batch: has_more.then(|| (offset + 50).to_string()),
    })
}

#[tauri::command]
pub async fn chat_media(
    room_id: String,
    filter: String,
    limit: Option<u16>,
) -> Result<Vec<TimelineItem>, String> {
    let data = core_engine::query_async(json!({
        "q": "chat_media",
        "chat_id": room_id,
        "filter": filter,
        "limit": limit.unwrap_or(60).clamp(1, 200),
    }))
    .await?;
    let msgs: Vec<EngineMessage> = if data.is_null() {
        Vec::new()
    } else {
        serde_json::from_value(data).map_err(|e| format!("invalid chat_media payload: {e}"))?
    };
    Ok(msgs.into_iter().map(map_message).collect())
}

#[tauri::command]
pub async fn forward_message(
    state: State<'_, LocalState>,
    source_room_id: String,
    event_id: String,
    target_room_id: String,
) -> Result<(), String> {
    let raw_id = event_id.trim();
    if raw_id.is_empty() {
        return Err("missing event id".to_owned());
    }
    let data = core_engine::query_async(json!({
        "q": "message",
        "chat_id": source_room_id,
        "id": raw_id,
    }))
    .await?;
    let msg: EngineMessage =
        serde_json::from_value(data).map_err(|e| format!("invalid message payload: {e}"))?;
    match msg.kind.as_str() {
        "deleted" | "sticker" | "notice" | "unsupported" => {
            return Err(format!("cannot forward {} message", msg.kind));
        }
        "text" => {
            if msg.text.trim().is_empty() {
                return Err("message body cannot be empty".to_owned());
            }
            let cmd = json!({
                "cmd": "send",
                "chat_id": target_room_id,
                "text": msg.text,
                "client_id": state.next_client_id(),
            });
            return core_engine::command_async(cmd).await;
        }
        "image" | "video" | "audio" | "voice" | "file" => {}
        other => return Err(format!("cannot forward {other} message")),
    }
    let bytes = query_media_file(
        &state.data_dir,
        json!({
            "q": "media",
            "chat_id": source_room_id,
            "id": raw_id,
            "thumbnail": false,
        }),
        Some(MAX_UPLOAD_BYTES as u64),
    )
    .await?;
    let client_id = state.next_client_id();
    let dir = upload_tmp_dir(&state.data_dir)?;
    cleanup_stale_files(&dir);
    let media = msg.media.as_ref();
    let filename = media
        .and_then(|m| (!m.filename.trim().is_empty()).then_some(m.filename.clone()))
        .unwrap_or_else(|| "attachment".to_owned());
    let mime = media
        .and_then(|m| (!m.mime.trim().is_empty()).then_some(m.mime.clone()))
        .unwrap_or_else(|| "application/octet-stream".to_owned());
    let safe_name = sanitize_filename(&filename);
    let file_path = dir.join(format!("{client_id}_{safe_name}"));
    let write_path = file_path.clone();
    tokio::task::spawn_blocking(move || write_private_file(&write_path, &bytes))
        .await
        .map_err(|e| format!("failed to stage forwarded media: {e}"))?
        .map_err(|e| format!("failed to stage forwarded media: {e}"))?;
    let mut cmd = json!({
        "cmd": "send_media",
        "chat_id": target_room_id,
        "path": file_path.to_string_lossy(),
        "filename": filename,
        "mime": mime,
        "voice": msg.kind == "voice",
        "client_id": client_id,
    });
    if !msg.text.trim().is_empty() {
        cmd["caption"] = json!(msg.text);
    }
    if let Some(dur) = media.map(|m| m.duration_ms).filter(|d| *d > 0) {
        cmd["duration_ms"] = json!(dur);
    }
    core_engine::command_async(cmd).await
}

#[tauri::command]
pub async fn get_folders(state: State<'_, LocalState>) -> Result<Vec<Folder>, String> {
    let data_dir = state.data_dir.clone();
    tokio::task::spawn_blocking(move || load_folders(&data_dir))
        .await
        .map_err(|e| format!("folders load task failed: {e}"))?
}

#[tauri::command]
pub async fn save_folders(
    state: State<'_, LocalState>,
    folders: Vec<Folder>,
) -> Result<(), String> {
    let data_dir = state.data_dir.clone();
    tokio::task::spawn_blocking(move || persist_folders(&data_dir, &folders))
        .await
        .map_err(|e| format!("folders save task failed: {e}"))?
}

#[derive(serde::Serialize, serde::Deserialize)]
pub struct CacheInfoPayload {
    pub media_bytes: i64,
    pub avatar_bytes: i64,
    pub files: i64,
}

async fn engine_cache_info() -> Result<CacheInfoPayload, String> {
    let data = core_engine::query_async(json!({ "q": "cache_info" })).await?;
    serde_json::from_value(data).map_err(|e| format!("invalid cache payload: {e}"))
}

#[tauri::command]
pub async fn cache_info() -> Result<CacheInfoPayload, String> {
    engine_cache_info().await
}

#[tauri::command]
pub async fn clear_media_cache() -> Result<u64, String> {
    let before = engine_cache_info().await?;
    core_engine::command_async(json!({ "cmd": "clear_media_cache" })).await?;
    let after = engine_cache_info().await?;
    let total = |info: &CacheInfoPayload| {
        info.media_bytes.max(0) as u64 + info.avatar_bytes.max(0) as u64
    };
    Ok(total(&before).saturating_sub(total(&after)))
}

#[tauri::command]
pub async fn startup_error(
    state: State<'_, LocalState>,
) -> Result<Option<crate::local::StartupFailure>, String> {
    Ok(state.startup_failure())
}

#[derive(serde::Deserialize, Default)]
struct EngineDiagnostics {
    #[serde(default)]
    schema_version: i64,
    #[serde(default)]
    chats: i64,
    #[serde(default)]
    messages: i64,
    #[serde(default)]
    pending: i64,
}

fn file_size(path: &Path) -> u64 {
    std::fs::metadata(path).map(|meta| meta.len()).unwrap_or(0)
}

#[tauri::command]
pub async fn export_diagnostics(
    app: AppHandle,
    state: State<'_, LocalState>,
) -> Result<String, String> {
    let data = core_engine::query_async(json!({ "q": "diagnostics" })).await?;
    let info: EngineDiagnostics = serde_json::from_value(data).unwrap_or_default();
    let engine_dir = state.data_dir.join("engine");
    let sync = state.sync_state_event().await;
    let accounts = {
        let conn = state.conn_state.lock().await;
        let mut parts: Vec<String> = conn
            .wa
            .iter()
            .map(|(slug, value)| format!("whatsapp {slug}={value}"))
            .collect();
        if !conn.tg_state.is_empty() {
            parts.push(format!("telegram={}", conn.tg_state));
        }
        if parts.is_empty() {
            "none linked".to_owned()
        } else {
            parts.join("; ")
        }
    };
    let last_error = sync.detail.clone();
    let input = crate::diagnostics::DiagnosticsInput {
        version: app.package_info().version.to_string(),
        os: std::env::consts::OS.to_owned(),
        arch: std::env::consts::ARCH.to_owned(),
        data_dir: state.data_dir.to_string_lossy().into_owned(),
        database_bytes: file_size(&engine_dir.join("meld.db")),
        log_bytes: file_size(&engine_dir.join("logs").join("meld.log")),
        schema_version: info.schema_version,
        chats: info.chats,
        messages: info.messages,
        pending: info.pending,
        sync_state: sync.state.clone(),
        accounts,
        last_error,
        log_tail: crate::diagnostics::read_log_tail(
            &engine_dir.join("logs").join("meld.log"),
            64 * 1024,
        ),
    };
    let text = crate::diagnostics::format_diagnostics(&input);
    let downloads = app
        .path()
        .download_dir()
        .map_err(|e| format!("download directory unavailable: {e}"))?;
    std::fs::create_dir_all(&downloads).map_err(|e| e.to_string())?;
    let stamp = crate::diagnostics::utc_stamp(SystemTime::now());
    let path = downloads.join(format!("Meld Diagnostics {stamp}.txt"));
    tokio::fs::write(&path, text)
        .await
        .map_err(|e| format!("write diagnostics: {e}"))?;
    Ok(path.to_string_lossy().into_owned())
}

#[tauri::command]
pub fn autostart_enabled(app: AppHandle) -> Result<bool, String> {
    app.autolaunch().is_enabled().map_err(|e| e.to_string())
}

#[tauri::command]
pub fn set_autostart(app: AppHandle, enabled: bool) -> Result<(), String> {
    let manager = app.autolaunch();
    if enabled {
        manager.enable().map_err(|e| e.to_string())
    } else {
        manager.disable().map_err(|e| e.to_string())
    }
}

#[cfg(test)]
mod tests {
    use super::{is_openable_url, peek_limit, sanitize_filename, unique_download_path};
    use std::time::{SystemTime, UNIX_EPOCH};

    #[test]
    fn unique_download_path_appends_counter() {
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("time")
            .as_nanos();
        let dir = std::env::temp_dir().join(format!("meld-dl-test-{nanos}"));
        std::fs::create_dir_all(&dir).expect("mkdir");
        let first = unique_download_path(&dir, "report.pdf");
        assert_eq!(first, dir.join("report.pdf"));
        std::fs::write(&first, b"a").expect("write");
        let second = unique_download_path(&dir, "report.pdf");
        assert_eq!(second, dir.join("report (1).pdf"));
        std::fs::write(&second, b"b").expect("write");
        let third = unique_download_path(&dir, "report.pdf");
        assert_eq!(third, dir.join("report (2).pdf"));
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn open_external_scheme_allow_list() {
        assert!(is_openable_url("https://example.com"));
        assert!(is_openable_url("HTTPS://example.com"));
        assert!(is_openable_url("http://example.com"));
        assert!(is_openable_url("mailto:a@b.co"));
        assert!(!is_openable_url("https://"));
        assert!(!is_openable_url("http://   "));
        assert!(!is_openable_url("mailto:"));
        assert!(!is_openable_url("https://example.com\nfoo"));
        assert!(!is_openable_url("https://example.com\x00"));
        assert!(!is_openable_url("javascript:alert(1)"));
        assert!(!is_openable_url("file:///etc/passwd"));
        assert!(!is_openable_url("-a"));
        assert!(!is_openable_url(""));
    }

    #[test]
    fn sanitize_filename_strips_leading_dots() {
        assert_eq!(sanitize_filename(".zshrc"), "zshrc");
        assert_eq!(sanitize_filename("..foo"), "foo");
        assert_eq!(sanitize_filename("..."), "attachment");
        assert_eq!(sanitize_filename("report.pdf"), "report.pdf");
    }

    #[test]
    fn peek_limit_defaults_and_clamps() {
        assert_eq!(peek_limit(None), 20);
        assert_eq!(peek_limit(Some(0)), 1);
        assert_eq!(peek_limit(Some(5)), 5);
    }
}
