pub mod mapper;

use std::{
    collections::{BTreeMap, HashMap, HashSet},
    path::{Path, PathBuf},
    sync::{
        atomic::{AtomicU64, Ordering},
        OnceLock,
    },
    time::{Duration, SystemTime, UNIX_EPOCH},
};

use serde_json::json;
use tauri::{AppHandle, Emitter, Manager};
use tokio::sync::{mpsc, watch, Mutex, RwLock};

use crate::{
    dto::{Folder, RoomSummary, SyncStateEvent, TimelineUpdateEvent},
    engine,
};

use self::mapper::{
    map_chat, map_message, map_typing_event, sort_room_summaries, EngineChat, EngineMessage,
    EngineTypingEvent,
};

#[derive(Debug, Clone)]
pub struct OpenRoomState {
    pub room_id: String,
    pub oldest_raw_id: Option<String>,
    pub latest: Option<(String, i64)>,
    pub anchored: bool,
    pub generation: u64,
}

#[derive(Debug, Clone, Default)]
pub struct ConnectionStates {
    pub wa: BTreeMap<String, String>,
    pub tg_state: String,
    pub last_error: Option<String>,
}

impl ConnectionStates {
    fn has_reconnecting(&self) -> bool {
        self.wa
            .values()
            .any(|state| !matches!(state.as_str(), "" | "logged_out" | "connected"))
            || !matches!(self.tg_state.as_str(), "" | "logged_out" | "connected")
    }
}

fn wa_slug(raw: &str) -> &str {
    if raw.trim().is_empty() {
        "wa1"
    } else {
        raw
    }
}

#[derive(Debug, Clone, serde::Serialize)]
pub struct StartupFailure {
    pub message: String,
    pub data_dir: String,
}

pub struct LocalState {
    pub data_dir: PathBuf,
    startup_error: std::sync::Mutex<Option<StartupFailure>>,
    pub open_room: Mutex<Option<OpenRoomState>>,
    pub room_gen: AtomicU64,
    pub client_seq: AtomicU64,
    pub avatar_cache: RwLock<HashMap<String, bool>>,
    pub conn_state: Mutex<ConnectionStates>,
    pub messages_seq: watch::Sender<u64>,
}

impl LocalState {
    pub fn new(data_dir: PathBuf) -> Self {
        let (messages_seq, _) = watch::channel(0u64);
        Self {
            startup_error: std::sync::Mutex::new(None),
            data_dir,
            open_room: Mutex::new(None),
            room_gen: AtomicU64::new(0),
            client_seq: AtomicU64::new(1),
            avatar_cache: RwLock::new(HashMap::new()),
            conn_state: Mutex::new(ConnectionStates::default()),
            messages_seq,
        }
    }

    pub fn set_startup_error(&self, message: String) {
        if let Ok(mut slot) = self.startup_error.lock() {
            *slot = Some(StartupFailure {
                message,
                data_dir: self.data_dir.to_string_lossy().into_owned(),
            });
        }
    }

    pub fn startup_failure(&self) -> Option<StartupFailure> {
        self.startup_error
            .lock()
            .ok()
            .and_then(|slot| slot.clone())
    }

    pub fn next_client_id(&self) -> String {
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0);
        let seq = self.client_seq.fetch_add(1, Ordering::Relaxed);
        format!("local_{nanos}_{seq}")
    }

    pub async fn sync_state_event(&self) -> SyncStateEvent {
        let guard = self.conn_state.lock().await;
        let wa_connected = guard.wa.values().filter(|s| s.as_str() == "connected").count();
        let wa_reconnecting = guard
            .wa
            .values()
            .filter(|s| !matches!(s.as_str(), "" | "logged_out" | "connected"))
            .count();
        let tg_connected = guard.tg_state == "connected";
        let tg_reconnecting = !matches!(guard.tg_state.as_str(), "" | "logged_out" | "connected");

        if wa_connected > 0 || tg_connected {
            if wa_reconnecting > 0 || tg_reconnecting || guard.last_error.is_some() {
                let mut parts = Vec::new();
                if tg_reconnecting {
                    parts.push("Telegram reconnecting");
                }
                if wa_reconnecting > 0 {
                    parts.push("WhatsApp reconnecting");
                }
                let detail = if !parts.is_empty() {
                    Some(parts.join(" · "))
                } else {
                    guard.last_error.clone()
                };
                SyncStateEvent {
                    state: "degraded".to_owned(),
                    detail,
                }
            } else {
                SyncStateEvent {
                    state: "running".to_owned(),
                    detail: None,
                }
            }
        } else if let Some(err) = &guard.last_error {
            SyncStateEvent {
                state: "error".to_owned(),
                detail: Some(err.clone()),
            }
        } else {
            SyncStateEvent {
                state: "offline".to_owned(),
                detail: None,
            }
        }
    }
}

static EVENT_TX: OnceLock<mpsc::UnboundedSender<serde_json::Value>> = OnceLock::new();

pub fn handle_raw_event(value: serde_json::Value) {
    if let Some(tx) = EVENT_TX.get() {
        let _ = tx.send(value);
    }
}

pub async fn query_chats(state: &LocalState) -> Result<Vec<RoomSummary>, String> {
    let data = engine::query_async(json!({ "q": "chats" })).await?;
    let chats: Vec<EngineChat> = if data.is_null() {
        Vec::new()
    } else {
        serde_json::from_value(data).map_err(|e| format!("invalid chats payload: {e}"))?
    };

    {
        let mut cache = state.avatar_cache.write().await;
        cache.clear();
        for chat in &chats {
            cache.insert(chat.id.clone(), chat.has_avatar);
        }
    }

    let mut summaries: Vec<RoomSummary> = chats.into_iter().map(map_chat).collect();
    sort_room_summaries(&mut summaries);
    Ok(summaries)
}

pub async fn query_room_messages_around(
    chat_id: &str,
    event_id: &str,
    limit: usize,
) -> Result<Vec<EngineMessage>, String> {
    let data = engine::query_async(json!({
        "q": "around",
        "chat_id": chat_id,
        "id": event_id,
        "limit": limit,
    }))
    .await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid around payload: {e}"))
}

pub async fn query_room_messages(
    chat_id: &str,
    before_id: Option<&str>,
    limit: usize,
) -> Result<Vec<EngineMessage>, String> {
    let mut payload = json!({
        "q": "messages",
        "chat_id": chat_id,
        "limit": limit,
    });
    if let Some(bid) = before_id.filter(|s| !s.trim().is_empty()) {
        payload["before_id"] = json!(bid);
    }
    let data = engine::query_async(payload).await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid messages payload: {e}"))
}

pub async fn query_messages_by_ids(
    chat_id: &str,
    ids: &[String],
) -> Result<Vec<EngineMessage>, String> {
    let data = engine::query_async(json!({
        "q": "messages_by_ids",
        "chat_id": chat_id,
        "ids": ids,
    }))
    .await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid messages payload: {e}"))
}

pub fn extract_id_bounds(msgs: &[EngineMessage]) -> (Option<String>, Option<(String, i64)>) {
    let is_confirmed = |m: &&EngineMessage| {
        !m.id.trim().is_empty() && !matches!(m.status.as_str(), "pending" | "failed")
    };
    let oldest = msgs.iter().find(is_confirmed).map(|m| m.id.clone());
    let latest = msgs.iter().rev().find(is_confirmed).map(|m| (m.id.clone(), m.ts));
    (oldest, latest)
}

pub fn migrate_legacy_data_dir(data_dir: &Path, legacy_identifier: &str) -> Result<bool, String> {
    let Some(parent) = data_dir.parent() else {
        return Ok(false);
    };
    let legacy = parent.join(legacy_identifier);
    if !legacy.is_dir() {
        return Ok(false);
    }
    let legacy_engine = legacy.join("engine");
    let target_engine = data_dir.join("engine");
    if target_engine.join("meld.db").exists() {
        return Ok(false);
    }
    let mut moved = false;
    if legacy_engine.is_dir() {
        if target_engine.is_dir() {
            let empty = std::fs::read_dir(&target_engine)
                .map(|mut entries| entries.next().is_none())
                .unwrap_or(false);
            if !empty {
                return Err(format!(
                    "{} already has files",
                    target_engine.display()
                ));
            }
            std::fs::remove_dir(&target_engine)
                .map_err(|e| format!("clear {}: {e}", target_engine.display()))?;
        }
        ensure_private_dir(data_dir).map_err(|e| format!("create {}: {e}", data_dir.display()))?;
        std::fs::rename(&legacy_engine, &target_engine).map_err(|e| {
            format!(
                "move {} to {}: {e}",
                legacy_engine.display(),
                target_engine.display()
            )
        })?;
        moved = true;
    }
    let legacy_folders = legacy.join("folders.json");
    let target_folders = data_dir.join("folders.json");
    if legacy_folders.is_file() && !target_folders.exists() {
        ensure_private_dir(data_dir).map_err(|e| format!("create {}: {e}", data_dir.display()))?;
        std::fs::rename(&legacy_folders, &target_folders).map_err(|e| {
            format!(
                "move {} to {}: {e}",
                legacy_folders.display(),
                target_folders.display()
            )
        })?;
        moved = true;
    }
    Ok(moved)
}

pub fn ensure_private_dir(path: &Path) -> Result<(), String> {
    std::fs::create_dir_all(path).map_err(|e| e.to_string())?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(path, std::fs::Permissions::from_mode(0o700))
            .map_err(|e| e.to_string())?;
    }
    Ok(())
}

pub fn set_private_file_perms(path: &Path) -> Result<(), String> {
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(path, std::fs::Permissions::from_mode(0o600))
            .map_err(|e| e.to_string())?;
    }
    let _ = path;
    Ok(())
}

pub fn write_private_file(path: &Path, bytes: &[u8]) -> Result<(), String> {
    std::fs::write(path, bytes).map_err(|e| e.to_string())?;
    set_private_file_perms(path)?;
    Ok(())
}

pub fn upload_tmp_dir(data_dir: &Path) -> Result<PathBuf, String> {
    let dir = data_dir.join("upload_tmp");
    ensure_private_dir(&dir)?;
    Ok(dir)
}

pub fn cleanup_stale_files(dir: &Path) {
    let Ok(entries) = std::fs::read_dir(dir) else {
        return;
    };
    let max_age = Duration::from_secs(8 * 24 * 60 * 60);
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

pub fn folders_path(data_dir: &Path) -> PathBuf {
    data_dir.join("folders.json")
}

pub fn load_folders(data_dir: &Path) -> Result<Vec<Folder>, String> {
    let path = folders_path(data_dir);
    let raw = match std::fs::read(&path) {
        Ok(bytes) => bytes,
        Err(err) if err.kind() == std::io::ErrorKind::NotFound => return Ok(Vec::new()),
        Err(err) => return Err(err.to_string()),
    };
    let mut folders: Vec<Folder> = serde_json::from_slice(&raw).unwrap_or_else(|_| {
        let _ = std::fs::rename(&path, path.with_extension("json.bad"));
        Vec::new()
    });
    let mut remapped = false;
    for folder in &mut folders {
        for room in &mut folder.rooms {
            if let Some(scoped) = scope_legacy_wa_room(room) {
                *room = scoped;
                remapped = true;
            }
        }
    }
    folders.sort_by_key(|f| f.position);
    if remapped {
        persist_folders(data_dir, &folders)?;
    }
    Ok(folders)
}

fn scope_legacy_wa_room(room: &str) -> Option<String> {
    let jid = room.strip_prefix("wa:")?;
    if jid.is_empty() || jid.contains(':') {
        return None;
    }
    Some(format!("wa:wa1:{jid}"))
}

pub fn persist_folders(data_dir: &Path, folders: &[Folder]) -> Result<(), String> {
    ensure_private_dir(data_dir)?;
    let path = folders_path(data_dir);
    let tmp = path.with_extension("json.tmp");
    let bytes = serde_json::to_vec(folders).map_err(|e| e.to_string())?;
    write_private_file(&tmp, &bytes)?;
    std::fs::rename(&tmp, &path).map_err(|e| e.to_string())?;
    Ok(())
}

pub fn spawn_event_worker(app: &AppHandle) {
    let (tx, mut rx) = mpsc::unbounded_channel::<serde_json::Value>();
    if EVENT_TX.set(tx).is_err() {
        return;
    }

    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        while let Some(first) = rx.recv().await {
            let mut batch = vec![first];
            while let Ok(next) = rx.try_recv() {
                batch.push(next);
            }

            let state = app.state::<LocalState>();
            let mut state_changed = false;
            let mut refresh_chats = false;
            let mut changed_messages = HashMap::<String, HashSet<String>>::new();
            let mut latest_typing = HashMap::<String, serde_json::Value>::new();

            for ev in batch {
                let Some(kind) = ev.get("type").and_then(|v| v.as_str()) else {
                    continue;
                };
                match kind {
                    "wa_state" => {
                        if let Some(s) = ev.get("state").and_then(|v| v.as_str()) {
                            let account = wa_slug(
                                ev.get("account").and_then(|v| v.as_str()).unwrap_or_default(),
                            );
                            let mut conn = state.conn_state.lock().await;
                            if conn.wa.get(account).map(String::as_str) != Some(s) {
                                conn.wa.insert(account.to_owned(), s.to_owned());
                                if s == "connected" {
                                    refresh_chats = true;
                                    if !conn.has_reconnecting() {
                                        conn.last_error = None;
                                    }
                                }
                                state_changed = true;
                            }
                        }
                    }
                    "tg_state" => {
                        if let Some(s) = ev.get("state").and_then(|v| v.as_str()) {
                            let mut conn = state.conn_state.lock().await;
                            if conn.tg_state != s {
                                conn.tg_state = s.to_owned();
                                if s == "connected" {
                                    refresh_chats = true;
                                    if !conn.has_reconnecting() {
                                        conn.last_error = None;
                                    }
                                }
                                state_changed = true;
                            }
                        }
                    }
                    "error" => {
                        if let Some(msg) = ev.get("message").and_then(|v| v.as_str())
                            && !msg.trim().is_empty()
                        {
                            let mut conn = state.conn_state.lock().await;
                            conn.last_error = Some(msg.to_owned());
                            state_changed = true;
                        }
                    }
                    "chats_changed" => {
                        refresh_chats = true;
                    }
                    "messages_changed" => {
                        if let Some(chat_id) = ev.get("chat_id").and_then(|v| v.as_str()) {
                            let ids = changed_messages.entry(chat_id.to_owned()).or_default();
                            if let Some(list) = ev.get("ids").and_then(|v| v.as_array()) {
                                ids.extend(list.iter().filter_map(|v| v.as_str()).map(str::to_owned));
                            }
                        }
                    }
                    "typing" => {
                        if let Some(chat_id) = ev.get("chat_id").and_then(|v| v.as_str()) {
                            latest_typing.insert(chat_id.to_owned(), ev);
                        }
                    }
                    _ => {}
                }
            }

            if state_changed {
                let sync_ev = state.sync_state_event().await;
                let _ = app.emit("sync_state", sync_ev);
            }

            if refresh_chats && let Ok(summaries) = query_chats(&state).await {
                crate::update_unread_badge(&app, &summaries);
                let _ = app.emit("rooms_updated", summaries);
            }

            if !changed_messages.is_empty() {
                let next_seq = state.messages_seq.borrow().wrapping_add(1);
                let _ = state.messages_seq.send(next_seq);

                let open_snapshot = {
                    let guard = state.open_room.lock().await;
                    guard
                        .as_ref()
                        .filter(|o| !o.anchored)
                        .map(|o| (o.room_id.clone(), o.generation))
                };

                if let Some((room_id, generation)) = open_snapshot
                    && let Some(ids) = changed_messages.remove(&room_id)
                    && !ids.is_empty()
                {
                    let ids: Vec<String> = ids.into_iter().collect();
                    if let Ok(msgs) = query_messages_by_ids(&room_id, &ids).await {
                        let (_, newest) = extract_id_bounds(&msgs);
                        let should_emit = {
                            let mut guard = state.open_room.lock().await;
                            if let Some(open) = guard.as_mut()
                                && open.room_id == room_id
                                && open.generation == generation
                            {
                                if let Some(newest) = newest
                                    && open.latest.as_ref().is_none_or(|(_, ts)| newest.1 >= *ts)
                                {
                                    open.latest = Some(newest);
                                }
                                true
                            } else {
                                false
                            }
                        };
                        if should_emit {
                            let removed = ids
                                .iter()
                                .filter(|id| !msgs.iter().any(|m| &m.id == *id))
                                .map(|id| match id.strip_prefix("pending:") {
                                    Some(client_id) => format!("local:{client_id}"),
                                    None => id.clone(),
                                })
                                .collect();
                            let items = msgs.into_iter().map(map_message).collect();
                            let _ = app.emit(
                                "timeline_items",
                                TimelineUpdateEvent {
                                    room_id,
                                    items,
                                    removed,
                                    prepend: false,
                                },
                            );
                        }
                    }
                }
            }

            if !latest_typing.is_empty() {
                let open_room_id = {
                    let guard = state.open_room.lock().await;
                    guard.as_ref().map(|o| o.room_id.clone())
                };
                if let Some(open_id) = open_room_id
                    && let Some(typing_val) = latest_typing.remove(&open_id)
                    && let Ok(parsed) = serde_json::from_value::<EngineTypingEvent>(typing_val)
                {
                    let _ = app.emit("typing_update", map_typing_event(parsed));
                }
            }
        }
    });
}

#[cfg(test)]
mod tests {
    use super::{
        extract_id_bounds, migrate_legacy_data_dir, scope_legacy_wa_room, EngineMessage, LocalState,
    };
    use std::path::PathBuf;

    fn msg(id: &str, status: &str) -> EngineMessage {
        EngineMessage {
            id: id.to_owned(),
            chat_id: "tg:user:1".to_owned(),
            sender_id: String::new(),
            sender_name: String::new(),
            from_me: false,
            ts: 0,
            kind: "text".to_owned(),
            text: String::new(),
            media: None,
            reply_to: None,
            reactions: Vec::new(),
            edited: false,
            status: status.to_owned(),
            error: String::new(),
            client_id: String::new(),
        }
    }

    #[test]
    fn anchored_window_bounds_ignore_pending_edges() {
        let msgs = vec![
            msg("pending:abc", "pending"),
            msg("41", "sent"),
            msg("42", "sent"),
            msg("pending:def", "failed"),
        ];
        let (oldest, latest) = extract_id_bounds(&msgs);
        assert_eq!(oldest.as_deref(), Some("41"));
        assert_eq!(latest, Some(("42".to_owned(), 0)));
    }

    #[test]
    fn migrates_legacy_data_dir_once() {
        let root = std::env::temp_dir().join(format!("meld-migrate-{}", std::process::id()));
        let legacy = root.join("org.meld.android");
        let target = root.join("org.meld.app");
        std::fs::create_dir_all(legacy.join("engine")).unwrap();
        std::fs::write(legacy.join("engine").join("meld.db"), b"db").unwrap();
        std::fs::write(legacy.join("folders.json"), b"[]").unwrap();

        assert!(migrate_legacy_data_dir(&target, "org.meld.android").unwrap());
        assert_eq!(
            std::fs::read(target.join("engine").join("meld.db")).unwrap(),
            b"db"
        );
        assert!(target.join("folders.json").is_file());
        assert!(!migrate_legacy_data_dir(&target, "org.meld.android").unwrap());
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn stores_startup_error_round_trip() {
        let state = LocalState::new(PathBuf::from("/tmp/meld-state"));
        assert!(state.startup_failure().is_none());
        state.set_startup_error("database was created by a newer Meld".to_owned());
        let failure = state.startup_failure().expect("startup failure");
        assert_eq!(failure.message, "database was created by a newer Meld");
        assert_eq!(failure.data_dir, "/tmp/meld-state");
    }

    #[test]
    fn scopes_legacy_whatsapp_room_ids_only() {
        assert_eq!(
            scope_legacy_wa_room("wa:15551234567@s.whatsapp.net"),
            Some("wa:wa1:15551234567@s.whatsapp.net".to_owned())
        );
        assert_eq!(
            scope_legacy_wa_room("wa:120363000000000000@g.us"),
            Some("wa:wa1:120363000000000000@g.us".to_owned())
        );
        assert_eq!(scope_legacy_wa_room("wa:wa1:15551234567@s.whatsapp.net"), None);
        assert_eq!(scope_legacy_wa_room("wa:wa2:15551234567@s.whatsapp.net"), None);
        assert_eq!(scope_legacy_wa_room("wa:"), None);
        assert_eq!(scope_legacy_wa_room("tg:user:42"), None);
        assert_eq!(scope_legacy_wa_room(""), None);
    }

    #[tokio::test]
    async fn reports_running_degraded_offline_and_error_sync_states() {
        let state = LocalState::new(PathBuf::from("/tmp/meld-sync"));

        let offline = state.sync_state_event().await;
        assert_eq!(offline.state, "offline");
        assert!(offline.detail.is_none());

        {
            let mut conn = state.conn_state.lock().await;
            conn.last_error = Some("network down".to_owned());
        }
        let err_state = state.sync_state_event().await;
        assert_eq!(err_state.state, "error");
        assert_eq!(err_state.detail.as_deref(), Some("network down"));

        {
            let mut conn = state.conn_state.lock().await;
            conn.last_error = None;
            conn.wa.insert("wa1".to_owned(), "connected".to_owned());
            conn.tg_state = "connecting".to_owned();
        }
        let degraded = state.sync_state_event().await;
        assert_eq!(degraded.state, "degraded");
        assert_eq!(degraded.detail.as_deref(), Some("Telegram reconnecting"));

        {
            let mut conn = state.conn_state.lock().await;
            conn.tg_state = "connected".to_owned();
        }
        let running = state.sync_state_event().await;
        assert_eq!(running.state, "running");
        assert!(running.detail.is_none());
    }
}
