use std::{
    collections::{HashMap, HashSet},
    path::PathBuf,
    pin::pin,
    sync::{
        atomic::{AtomicBool, Ordering},
        Arc,
    },
    time::Duration,
};

use futures_util::StreamExt;
use matrix_sdk::{
    latest_events::LatestEventValue,
    notification_settings::{NotificationSettings, RoomNotificationMode},
    ruma::events::{
        room::message::{MessageType, SyncRoomMessageEvent},
        AnyMessageLikeEventContent, AnySyncMessageLikeEvent, AnySyncTimelineEvent,
    },
    Client, Room, RoomState, SessionChange,
};
use matrix_sdk_ui::{
    eyeball_im::Vector,
    room_list_service::RoomListItem,
    sync_service::{State, SyncService},
};
use tauri::{AppHandle, Emitter, Manager};
use tokio::{
    sync::{broadcast::error::RecvError, mpsc, Mutex, RwLock},
    task::JoinHandle,
};

use crate::dto::{Network, RoomSummary, SessionExpiredEvent, SyncStateEvent};

use super::{session::clear_persisted_data, AppState};

use super::bridge::{probe_room_network, save_bridge_cache};

pub fn sort_room_summaries(summaries: &mut [RoomSummary]) {
    summaries.sort_by(|a, b| {
        b.is_pinned
            .cmp(&a.is_pinned)
            .then_with(|| b.last_ts.cmp(&a.last_ts))
            .then_with(|| a.name.cmp(&b.name))
    });
}

pub async fn build_room_summary(
    room: &Room,
    network: Network,
    notif_settings: &NotificationSettings,
) -> RoomSummary {
    let name = match room.cached_display_name() {
        Some(d) => d.to_string(),
        None => match room.display_name().await {
            Ok(d) => d.to_string(),
            Err(_) => room.room_id().to_string(),
        },
    };

    let avatar_url = room.avatar_url().map(|u| u.to_string());
    let is_dm = room.is_direct().await.unwrap_or(false);
    let is_pinned = room.is_favourite();
    let is_archived = room.is_low_priority();
    let is_muted = notif_settings
        .get_user_defined_room_notification_mode(room.room_id())
        .await
        == Some(RoomNotificationMode::Mute);
    let counts = room.unread_notification_counts();

    let latest = room.latest_event();
    let last_ts = latest
        .timestamp()
        .map(|ts| u64::from(ts.get()) as i64)
        .or_else(|| room.recency_stamp().map(|s| u64::from(s) as i64));

    let preview_msg = |msgtype: &MessageType, fallback: &str| -> String {
        match msgtype {
            MessageType::Image(i) => i
                .filename
                .as_deref()
                .filter(|f| !f.trim().is_empty() && f.trim() != i.body.trim())
                .map(|_| i.body.clone())
                .unwrap_or_else(|| {
                    if i.info
                        .as_ref()
                        .and_then(|x| x.mimetype.as_deref())
                        .is_some_and(|m| m.eq_ignore_ascii_case("image/gif"))
                    {
                        "GIF".to_owned()
                    } else {
                        "Photo".to_owned()
                    }
                }),
            MessageType::Video(v) => v
                .filename
                .as_deref()
                .filter(|f| !f.trim().is_empty() && f.trim() != v.body.trim())
                .map(|_| v.body.clone())
                .unwrap_or_else(|| "Video".to_owned()),
            MessageType::Audio(_) => "Audio".to_owned(),
            MessageType::File(f) => f
                .filename
                .as_deref()
                .filter(|n| !n.trim().is_empty())
                .unwrap_or("File")
                .to_owned(),
            _ => fallback.to_owned(),
        }
    };

    let last_preview = match latest {
        LatestEventValue::Remote(ev) => {
            let raw_str = ev.raw().json().get();
            match ev.raw().deserialize() {
                Ok(AnySyncTimelineEvent::MessageLike(AnySyncMessageLikeEvent::RoomMessage(
                    SyncRoomMessageEvent::Original(m),
                ))) => {
                    if matches!(m.content.msgtype, MessageType::Audio(_))
                        && (raw_str.contains("\"org.matrix.msc3245.voice\"")
                            || raw_str.contains("\"m.voice\""))
                    {
                        Some("Voice note".to_owned())
                    } else {
                        Some(preview_msg(&m.content.msgtype, m.content.body()))
                    }
                }
                Ok(AnySyncTimelineEvent::MessageLike(AnySyncMessageLikeEvent::Sticker(_))) => {
                    Some("Sticker".to_owned())
                }
                _ => None,
            }
        }
        LatestEventValue::LocalIsSending(local)
        | LatestEventValue::LocalHasBeenSent { value: local, .. }
        | LatestEventValue::LocalCannotBeSent(local) => match local.content.deserialize() {
            Ok(AnyMessageLikeEventContent::RoomMessage(m)) => {
                Some(preview_msg(&m.msgtype, m.body()))
            }
            Ok(AnyMessageLikeEventContent::Sticker(_)) => Some("Sticker".to_owned()),
            _ => None,
        },
        LatestEventValue::RemoteInvite { .. } | LatestEventValue::None => None,
    };

    RoomSummary {
        room_id: room.room_id().to_string(),
        name,
        avatar_url,
        network,
        is_dm,
        is_pinned,
        is_archived,
        is_muted,
        unread_count: counts.notification_count,
        highlight_count: counts.highlight_count,
        last_preview,
        last_ts,
    }
}

pub async fn collect_joined_summaries(
    client: &Client,
    bridge_cache: &RwLock<HashMap<String, Network>>,
) -> Vec<RoomSummary> {
    let notif_settings = client.notification_settings().await;
    let joined = client.joined_rooms();
    let mut summaries = Vec::with_capacity(joined.len());

    for room in joined {
        let network = {
            let cache = bridge_cache.read().await;
            cache
                .get(room.room_id().as_str())
                .copied()
                .unwrap_or(Network::Matrix)
        };
        summaries.push(build_room_summary(&room, network, &notif_settings).await);
    }

    sort_room_summaries(&mut summaries);
    summaries
}

pub fn spawn_sync_state_watcher(
    app: AppHandle,
    client: Client,
    sync_service: Arc<SyncService>,
    foreground: Arc<AtomicBool>,
) -> JoinHandle<()> {
    let mut state_sub = sync_service.state();

    tokio::spawn(async move {
        let initial_state = state_sub.get();
        if matches!(initial_state, State::Running) {
            client.send_queue().set_enabled(true).await;
        }
        let _ = app.emit("sync_state", map_sync_state(initial_state));

        let mut backoff = Duration::from_secs(1);
        while let Some(state) = state_sub.next().await {
            let restart = matches!(state, State::Error(_) | State::Terminated);
            if matches!(state, State::Running) {
                backoff = Duration::from_secs(1);
                client.send_queue().set_enabled(true).await;
            }
            let payload = map_sync_state(state);
            let _ = app.emit("sync_state", payload);

            if restart {
                tokio::time::sleep(backoff).await;
                backoff = (backoff * 2).min(Duration::from_secs(60));
                if foreground.load(Ordering::Relaxed) {
                    sync_service.start().await;
                }
            }
        }
    })
}

pub fn spawn_session_watcher(app: AppHandle, client: Client) -> JoinHandle<()> {
    let mut changes = client.subscribe_to_session_changes();

    tokio::spawn(async move {
        loop {
            match changes.recv().await {
                Ok(SessionChange::UnknownToken(data)) => {
                    tokio::spawn(async move {
                        let state = app.state::<AppState>();
                        let active = {
                            let mut guard = state.active.lock().await;
                            let same = guard.as_ref().is_some_and(|a| {
                                a.client.user_id() == client.user_id()
                                    && a.client.device_id() == client.device_id()
                            });
                            if same {
                                guard.take()
                            } else {
                                None
                            }
                        };
                        let Some(active) = active else {
                            return;
                        };
                        active.shutdown().await;
                        let _ = clear_persisted_data(&state.data_dir);
                        let _ = app.emit(
                            "session_expired",
                            SessionExpiredEvent {
                                soft_logout: data.soft_logout,
                            },
                        );
                    });
                    break;
                }
                Ok(_) | Err(RecvError::Lagged(_)) => {}
                Err(RecvError::Closed) => break,
            }
        }
    })
}

pub fn spawn_bridge_probe_worker(
    app: AppHandle,
    client: Client,
    bridge_cache: Arc<RwLock<HashMap<String, Network>>>,
    probing: Arc<Mutex<HashSet<String>>>,
    cache_path: PathBuf,
) -> (mpsc::UnboundedSender<Vec<Room>>, JoinHandle<()>) {
    let (tx, mut rx) = mpsc::unbounded_channel::<Vec<Room>>();

    let handle = tokio::spawn(async move {
        while let Some(batch) = rx.recv().await {
            let mut updated_cache = false;
            let mut any_non_matrix = false;

            for room in batch {
                let room_id = room.room_id().to_string();
                let resolved = probe_room_network(&client, &room).await;

                {
                    let mut probing_guard = probing.lock().await;
                    probing_guard.remove(&room_id);
                }

                if let Some(network) = resolved {
                    if network != Network::Matrix {
                        any_non_matrix = true;
                    }
                    let mut cache_guard = bridge_cache.write().await;
                    cache_guard.insert(room_id, network);
                    updated_cache = true;
                }
            }

            if updated_cache {
                let cache_guard = bridge_cache.read().await;
                save_bridge_cache(&cache_path, &cache_guard);
            }

            if any_non_matrix {
                let summaries = collect_joined_summaries(&client, &bridge_cache).await;
                let _ = app.emit("rooms_updated", summaries);
            }
        }
    });

    (tx, handle)
}

pub async fn spawn_room_list_watcher(
    app: AppHandle,
    client: Client,
    sync_service: &SyncService,
    bridge_cache: Arc<RwLock<HashMap<String, Network>>>,
    probing: Arc<Mutex<HashSet<String>>>,
    probe_tx: mpsc::UnboundedSender<Vec<Room>>,
) -> Result<JoinHandle<()>, String> {
    let room_list = sync_service
        .room_list_service()
        .all_rooms()
        .await
        .map_err(|e| e.to_string())?;

    let handle = tokio::spawn(async move {
        let (entries_stream, controller) = room_list.entries_with_dynamic_adapters(200);
        controller.set_filter(Box::new(|_| true));
        let _controller = controller;

        let mut rooms: Vector<RoomListItem> = Default::default();
        let mut entries_stream = pin!(entries_stream);

        while let Some(diffs) = entries_stream.next().await {
            for diff in diffs {
                diff.apply(&mut rooms);
            }

            let debounce = tokio::time::sleep(Duration::from_millis(40));
            tokio::pin!(debounce);
            loop {
                tokio::select! {
                    biased;
                    next_batch = entries_stream.next() => {
                        match next_batch {
                            Some(more) => {
                                for diff in more {
                                    diff.apply(&mut rooms);
                                }
                            }
                            None => break,
                        }
                    }
                    _ = &mut debounce => break,
                }
            }

            let notif_settings = client.notification_settings().await;
            let mut summaries = Vec::new();
            let mut to_probe = Vec::new();

            for item in rooms.iter() {
                if item.state() != RoomState::Joined {
                    continue;
                }
                let room: &Room = item;
                let room_id = room.room_id().as_str();

                let cached_network = {
                    let cache_guard = bridge_cache.read().await;
                    cache_guard.get(room_id).copied()
                };

                let network = match cached_network {
                    Some(n) => n,
                    None => {
                        let mut probing_guard = probing.lock().await;
                        if probing_guard.insert(room_id.to_owned()) {
                            to_probe.push(room.clone());
                        }
                        Network::Matrix
                    }
                };

                summaries.push(build_room_summary(room, network, &notif_settings).await);
            }

            sort_room_summaries(&mut summaries);
            let _ = app.emit("rooms_updated", summaries);

            if !to_probe.is_empty() {
                let _ = probe_tx.send(to_probe);
            }
        }
    });

    Ok(handle)
}

fn map_sync_state(state: State) -> SyncStateEvent {
    match state {
        State::Running => SyncStateEvent {
            state: "running".to_owned(),
            detail: None,
        },
        State::Error(err) => SyncStateEvent {
            state: "error".to_owned(),
            detail: Some(err.to_string()),
        },
        State::Offline | State::Idle | State::Terminated => SyncStateEvent {
            state: "offline".to_owned(),
            detail: None,
        },
    }
}
