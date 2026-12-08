use std::{
    collections::{HashMap, HashSet},
    pin::pin,
    sync::Arc,
};

use futures_util::StreamExt;
use matrix_sdk::{
    ruma::{
        events::room::{
            message::{FormattedBody, MessageFormat, MessageType},
            MediaSource,
        },
        OwnedEventId, OwnedUserId, UInt, UserId,
    },
    Room,
};
use matrix_sdk_ui::{
    eyeball_im::Vector,
    timeline::{
        EmbeddedEvent, EventSendState, InReplyToDetails, MsgLikeKind, RoomExt, ThreadSummary,
        Timeline, TimelineDetails, TimelineFocus, TimelineItem as SdkItem, TimelineItemContent,
        TimelineItemKind, TimelineReadReceiptTracking,
    },
};
use tauri::{AppHandle, Emitter};
use tokio::task::JoinHandle;

use crate::{
    core::media::encode_source,
    dto::{
        MediaAttachment, ReactionGroup, ReadReceipt, ReplyTo, ThreadSummaryDto, ThreadUpdateEvent,
        TimelineItem, TimelineUpdateEvent, TypingUpdateEvent, TypingUser,
    },
};

pub struct ActiveTimeline {
    pub room_id: String,
    pub timeline: Arc<Timeline>,
    pub watcher: JoinHandle<()>,
    pub typing_watcher: JoinHandle<()>,
}

impl ActiveTimeline {
    pub fn abort(self) {
        self.watcher.abort();
        self.typing_watcher.abort();
    }
}

pub struct ActiveThreadTimeline {
    pub room_id: String,
    pub root_event_id: String,
    pub timeline: Arc<Timeline>,
    pub watcher: JoinHandle<()>,
}

impl ActiveThreadTimeline {
    pub fn abort(self) {
        self.watcher.abort();
    }
}

fn html_formatted(formatted: Option<&FormattedBody>) -> Option<String> {
    formatted
        .filter(|f| f.format == MessageFormat::Html && !f.body.trim().is_empty())
        .map(|f| f.body.clone())
}

fn uint_to_u32(val: Option<UInt>) -> Option<u32> {
    val.and_then(|v| u32::try_from(u64::from(v)).ok())
}

fn uint_to_u64(val: Option<UInt>) -> Option<u64> {
    val.map(u64::from)
}

fn media_caption(body: &str, filename: Option<&str>) -> Option<String> {
    let trimmed_body = body.trim();
    if trimmed_body.is_empty() {
        return None;
    }
    match filename.map(str::trim).filter(|f| !f.is_empty()) {
        Some(fname) if fname != trimmed_body => Some(body.to_owned()),
        _ => None,
    }
}

fn is_sticker_filename(name: &str, ext: &str) -> bool {
    let lower = name.trim().to_ascii_lowercase();
    lower.ends_with(ext) && (lower.starts_with("sticker") || lower.contains("_sticker"))
}

fn within_sticker_bounds(width: Option<u32>, height: Option<u32>) -> bool {
    match (width, height) {
        (Some(w), Some(h)) => w <= 512 && h <= 512,
        _ => true,
    }
}

fn raw_json_has_gif_flag(raw: Option<&str>) -> bool {
    let Some(json) = raw else {
        return false;
    };
    json.contains("\"fi.mau.gif\":true")
        || json.contains("\"fi.mau.loop\":true")
        || json.contains("\"xyz.amorgan.gif\":true")
        || json.contains("\"com.beeper.gif\":true")
}

fn raw_json_is_voice(raw: Option<&str>) -> bool {
    let Some(json) = raw else {
        return false;
    };
    json.contains("\"org.matrix.msc3245.voice\"") || json.contains("\"m.voice\"")
}

fn resample_waveform(values: &[u16], target_len: usize) -> Option<Vec<u16>> {
    if values.is_empty() || target_len == 0 {
        return None;
    }
    let peak = values.iter().copied().max().unwrap_or(0).max(1) as f32;
    let mut out = Vec::with_capacity(target_len);
    for idx in 0..target_len {
        let start = idx * values.len() / target_len;
        let end = (((idx + 1) * values.len()) / target_len).max(start + 1).min(values.len());
        let slice_max = values[start..end].iter().copied().max().unwrap_or(0) as f32;
        let normalized = ((slice_max / peak) * 100.0).round().clamp(8.0, 100.0) as u16;
        out.push(normalized);
    }
    Some(out)
}

fn raw_json_waveform(raw: Option<&str>) -> Option<Vec<u16>> {
    let json = raw?;
    if !json.contains("\"waveform\"") {
        return None;
    }
    let parsed: serde_json::Value = serde_json::from_str(json).ok()?;
    let content = parsed.get("content").unwrap_or(&parsed);
    let audio_obj = content
        .get("org.matrix.msc1767.audio")
        .or_else(|| content.get("m.audio"))?;
    let arr = audio_obj.get("waveform")?.as_array()?;
    let values: Vec<u16> = arr
        .iter()
        .filter_map(|v| v.as_u64())
        .map(|v| v.min(1024) as u16)
        .collect();
    resample_waveform(&values, 32)
}

fn is_animated_sticker_mime(mime: Option<&str>) -> bool {
    let Some(m) = mime.map(str::to_ascii_lowercase) else {
        return false;
    };
    m == "image/gif"
        || m == "image/apng"
        || m == "image/webp"
        || m.starts_with("video/")
        || m == "application/x-tgsticker"
        || m == "application/json"
}

fn summarize_embedded(embedded: &EmbeddedEvent) -> String {
    match &embedded.content {
        TimelineItemContent::MsgLike(msg_like) => match &msg_like.kind {
            MsgLikeKind::Message(msg) => match msg.msgtype() {
                MessageType::Text(t) => t.body.clone(),
                MessageType::Notice(n) => n.body.clone(),
                MessageType::Emote(e) => format!("* {}", e.body),
                MessageType::Image(i) => {
                    media_caption(&i.body, i.filename.as_deref()).unwrap_or_else(|| {
                        if i.info
                            .as_ref()
                            .and_then(|info| info.mimetype.as_deref())
                            .is_some_and(|m| m.eq_ignore_ascii_case("image/gif"))
                        {
                            "GIF".to_owned()
                        } else {
                            "Photo".to_owned()
                        }
                    })
                }
                MessageType::Video(v) => {
                    media_caption(&v.body, v.filename.as_deref()).unwrap_or_else(|| "Video".to_owned())
                }
                MessageType::Audio(_) => "Audio".to_owned(),
                MessageType::File(f) => f
                    .filename
                    .as_deref()
                    .filter(|n| !n.trim().is_empty())
                    .or_else(|| (!f.body.trim().is_empty()).then_some(f.body.as_str()))
                    .unwrap_or("File")
                    .to_owned(),
                _ => msg.body().to_owned(),
            },
            MsgLikeKind::Redacted => "Message deleted".to_owned(),
            MsgLikeKind::Sticker(_) => "Sticker".to_owned(),
            MsgLikeKind::Poll(p) => p.results().question.clone(),
            MsgLikeKind::UnableToDecrypt(_) => "Unable to decrypt message".to_owned(),
            _ => "Message".to_owned(),
        },
        _ => "Message".to_owned(),
    }
}

fn map_thread_summary(summary: &ThreadSummary) -> Option<ThreadSummaryDto> {
    if summary.num_replies == 0 {
        return None;
    }
    let (latest_preview, latest_sender_name) = match &summary.latest_event {
        TimelineDetails::Ready(embedded) => {
            let sender_name = match &embedded.sender_profile {
                TimelineDetails::Ready(profile) => profile.display_name.clone(),
                _ => None,
            }
            .or_else(|| Some(embedded.sender.to_string()));
            (Some(summarize_embedded(embedded)), sender_name)
        }
        _ => (None, None),
    };
    Some(ThreadSummaryDto {
        reply_count: summary.num_replies,
        latest_preview,
        latest_sender_name,
    })
}

fn map_reply_to(details: &InReplyToDetails) -> ReplyTo {
    match &details.event {
        TimelineDetails::Ready(embedded) => {
            let sender_name = match &embedded.sender_profile {
                TimelineDetails::Ready(profile) => profile.display_name.clone(),
                _ => None,
            };
            ReplyTo {
                event_id: details.event_id.to_string(),
                sender: embedded.sender.to_string(),
                sender_name,
                preview: summarize_embedded(embedded),
            }
        }
        _ => ReplyTo {
            event_id: details.event_id.to_string(),
            sender: String::new(),
            sender_name: None,
            preview: "Original message".to_owned(),
        },
    }
}

fn spawn_missing_reply_fetches(
    timeline: &Arc<Timeline>,
    items: &Vector<Arc<SdkItem>>,
    requested: &mut HashSet<OwnedEventId>,
) {
    let mut to_fetch = Vec::new();
    for item in items.iter() {
        let TimelineItemKind::Event(ev) = item.kind() else {
            continue;
        };
        let TimelineItemContent::MsgLike(msg_like) = ev.content() else {
            continue;
        };
        let Some(reply) = &msg_like.in_reply_to else {
            continue;
        };
        if matches!(reply.event, TimelineDetails::Ready(_) | TimelineDetails::Pending) {
            continue;
        }
        let Some(event_id) = ev.event_id() else {
            continue;
        };
        let owned = event_id.to_owned();
        if requested.insert(owned.clone()) {
            to_fetch.push(owned);
        }
    }

    if to_fetch.is_empty() {
        return;
    }

    let tl = timeline.clone();
    tokio::spawn(async move {
        for event_id in to_fetch {
            let _ = tl.fetch_details_for_event(&event_id).await;
        }
    });
}

async fn resolve_member_name(
    room: &Room,
    user_id: &UserId,
    cache: &mut HashMap<OwnedUserId, Option<String>>,
) -> Option<String> {
    if let Some(cached) = cache.get(user_id) {
        return cached.clone();
    }
    let name = room
        .get_member_no_sync(user_id)
        .await
        .ok()
        .flatten()
        .and_then(|m| m.display_name().map(str::to_owned));
    cache.insert(user_id.to_owned(), name.clone());
    name
}

pub async fn open_room_timeline(
    app: AppHandle,
    room: Room,
    initial_limit: u16,
) -> Result<(ActiveTimeline, Vec<TimelineItem>), String> {
    let room_id = room.room_id().to_string();
    let own_user_id: OwnedUserId = room.own_user_id().to_owned();
    let timeline = Arc::new(
        room.timeline_builder()
            .with_focus(TimelineFocus::Live {
                hide_threaded_events: true,
            })
            .track_read_marker_and_receipts(TimelineReadReceiptTracking::MessageLikeEvents)
            .build()
            .await
            .map_err(|e| e.to_string())?,
    );

    let (initial_items, stream) = timeline.subscribe().await;
    let mut mapped = map_timeline_items(&room, &initial_items, &own_user_id).await;

    if mapped.len() < initial_limit as usize {
        let _ = timeline.paginate_backwards(initial_limit).await;
    }

    let (refreshed_items, stream) = if mapped.len() < initial_limit as usize {
        drop(stream);
        let (items, next_stream) = timeline.subscribe().await;
        mapped = map_timeline_items(&room, &items, &own_user_id).await;
        (items, next_stream)
    } else {
        (initial_items, stream)
    };

    let mut requested_replies = HashSet::new();
    spawn_missing_reply_fetches(&timeline, &refreshed_items, &mut requested_replies);

    let emit_room_id = room_id.clone();
    let watcher_timeline = timeline.clone();
    let watcher_room = room.clone();
    let watcher_app = app.clone();
    let watcher = tokio::spawn(async move {
        let mut items: Vector<Arc<SdkItem>> = refreshed_items;
        let mut stream = pin!(stream);

        while let Some(diffs) = stream.next().await {
            for diff in diffs {
                diff.apply(&mut items);
            }
            spawn_missing_reply_fetches(&watcher_timeline, &items, &mut requested_replies);
            let payload = TimelineUpdateEvent {
                room_id: emit_room_id.clone(),
                items: map_timeline_items(&watcher_room, &items, &own_user_id).await,
            };
            let _ = watcher_app.emit("timeline_items", payload);
        }
    });

    let typing_room_id = room_id.clone();
    let typing_room = room.clone();
    let (typing_guard, mut typing_rx) = room.subscribe_to_typing_notifications();
    let typing_watcher = tokio::spawn(async move {
        let _guard = typing_guard;
        let mut name_cache: HashMap<OwnedUserId, Option<String>> = HashMap::new();
        while let Ok(user_ids) = typing_rx.recv().await {
            let mut users = Vec::with_capacity(user_ids.len());
            for uid in user_ids {
                let display_name = resolve_member_name(&typing_room, &uid, &mut name_cache).await;
                users.push(TypingUser {
                    user_id: uid.to_string(),
                    display_name,
                });
            }
            let _ = app.emit(
                "typing_update",
                TypingUpdateEvent {
                    room_id: typing_room_id.clone(),
                    users,
                },
            );
        }
    });

    Ok((
        ActiveTimeline {
            room_id,
            timeline,
            watcher,
            typing_watcher,
        },
        mapped,
    ))
}

pub async fn open_thread_timeline(
    app: AppHandle,
    room: Room,
    root_event_id: OwnedEventId,
    initial_limit: u16,
) -> Result<(ActiveThreadTimeline, Vec<TimelineItem>), String> {
    let room_id = room.room_id().to_string();
    let root_id_str = root_event_id.to_string();
    let own_user_id: OwnedUserId = room.own_user_id().to_owned();
    let timeline = Arc::new(
        room.timeline_builder()
            .with_focus(TimelineFocus::Thread {
                thread_id: root_event_id,
            })
            .build()
            .await
            .map_err(|e| e.to_string())?,
    );

    let (initial_items, stream) = timeline.subscribe().await;
    let mut mapped = map_timeline_items(&room, &initial_items, &own_user_id).await;

    if mapped.len() < initial_limit as usize {
        let _ = timeline.paginate_backwards(initial_limit).await;
    }

    let (refreshed_items, stream) = if mapped.len() < initial_limit as usize {
        drop(stream);
        let (items, next_stream) = timeline.subscribe().await;
        mapped = map_timeline_items(&room, &items, &own_user_id).await;
        (items, next_stream)
    } else {
        (initial_items, stream)
    };

    let emit_room_id = room_id.clone();
    let emit_root_id = root_id_str.clone();
    let watcher_room = room.clone();
    let watcher = tokio::spawn(async move {
        let mut items: Vector<Arc<SdkItem>> = refreshed_items;
        let mut stream = pin!(stream);

        while let Some(diffs) = stream.next().await {
            for diff in diffs {
                diff.apply(&mut items);
            }
            let payload = ThreadUpdateEvent {
                room_id: emit_room_id.clone(),
                root_event_id: emit_root_id.clone(),
                items: map_timeline_items(&watcher_room, &items, &own_user_id).await,
            };
            let _ = app.emit("thread_items", payload);
        }
    });

    Ok((
        ActiveThreadTimeline {
            room_id,
            root_event_id: root_id_str,
            timeline,
            watcher,
        },
        mapped,
    ))
}

pub async fn map_timeline_items(
    room: &Room,
    items: &Vector<Arc<SdkItem>>,
    own_user_id: &UserId,
) -> Vec<TimelineItem> {
    let mut out = Vec::with_capacity(items.len());
    let mut member_names: HashMap<OwnedUserId, Option<String>> = HashMap::new();
    let queue_enabled = room.send_queue().is_enabled();

    for item in items.iter() {
        let TimelineItemKind::Event(ev) = item.kind() else {
            continue;
        };

        let raw_json = ev.original_json().map(|r| r.json().get());

        let (kind, body, formatted_body, media, reply_to, thread_summary, edited) = match ev.content()
        {
            TimelineItemContent::MsgLike(msg_like) => {
                let reply_to = msg_like.in_reply_to.as_ref().map(map_reply_to);
                let thread_summary = msg_like.thread_summary.as_ref().and_then(map_thread_summary);
                match &msg_like.kind {
                    MsgLikeKind::Message(msg) => {
                        let (kind, body, formatted_body, media) = match msg.msgtype() {
                            MessageType::Text(t) => (
                                "text",
                                Some(t.body.clone()),
                                html_formatted(t.formatted.as_ref()),
                                None,
                            ),
                            MessageType::Notice(n) => (
                                "notice",
                                Some(n.body.clone()),
                                html_formatted(n.formatted.as_ref()),
                                None,
                            ),
                            MessageType::Emote(e) => (
                                "text",
                                Some(format!("* {}", e.body)),
                                html_formatted(e.formatted.as_ref()).map(|h| format!("* {h}")),
                                None,
                            ),
                            MessageType::Image(i) => {
                                let info = i.info.as_deref();
                                let mime = info.and_then(|x| x.mimetype.clone());
                                let width = uint_to_u32(info.and_then(|x| x.width));
                                let height = uint_to_u32(info.and_then(|x| x.height));
                                let size = uint_to_u64(info.and_then(|x| x.size));
                                let caption = media_caption(&i.body, i.filename.as_deref());
                                let display_name = i
                                    .filename
                                    .clone()
                                    .filter(|f| !f.trim().is_empty())
                                    .or_else(|| {
                                        (!i.body.trim().is_empty()).then(|| i.body.clone())
                                    });
                                let is_gif = mime
                                    .as_deref()
                                    .is_some_and(|m| m.eq_ignore_ascii_case("image/gif"))
                                    || raw_json_has_gif_flag(raw_json);
                                let is_sticker = caption.is_none()
                                    && mime
                                        .as_deref()
                                        .is_some_and(|m| m.eq_ignore_ascii_case("image/webp"))
                                    && within_sticker_bounds(width, height)
                                    && display_name
                                        .as_deref()
                                        .is_some_and(|n| is_sticker_filename(n, ".webp"));
                                let is_animated = is_gif
                                    || is_sticker
                                    || mime
                                        .as_deref()
                                        .is_some_and(|m| m.eq_ignore_ascii_case("image/apng"));
                                let attachment = encode_source(&i.source).map(|source| MediaAttachment {
                                    source,
                                    thumbnail_source: info
                                        .and_then(|x| x.thumbnail_source.as_ref())
                                        .and_then(encode_source),
                                    thumbnail_mime: info
                                        .and_then(|x| x.thumbnail_info.as_deref())
                                        .and_then(|t| t.mimetype.clone()),
                                    mime,
                                    filename: display_name,
                                    size,
                                    width,
                                    height,
                                    duration_ms: None,
                                    is_animated,
                                    is_gif,
                                    is_voice: false,
                                    waveform: None,
                                });
                                let formatted = if caption.is_some() {
                                    html_formatted(i.formatted.as_ref())
                                } else {
                                    None
                                };
                                (
                                    if is_sticker { "sticker" } else { "image" },
                                    if is_sticker { Some(i.body.clone()) } else { caption },
                                    formatted,
                                    attachment,
                                )
                            }
                            MessageType::Video(v) => {
                                let info = v.info.as_deref();
                                let mime = info.and_then(|x| x.mimetype.clone());
                                let width = uint_to_u32(info.and_then(|x| x.width));
                                let height = uint_to_u32(info.and_then(|x| x.height));
                                let size = uint_to_u64(info.and_then(|x| x.size));
                                let duration_ms = info
                                    .and_then(|x| x.duration)
                                    .and_then(|d| u64::try_from(d.as_millis()).ok());
                                let caption = media_caption(&v.body, v.filename.as_deref());
                                let display_name = v
                                    .filename
                                    .clone()
                                    .filter(|f| !f.trim().is_empty())
                                    .or_else(|| {
                                        (!v.body.trim().is_empty()).then(|| v.body.clone())
                                    });
                                let is_sticker = caption.is_none()
                                    && mime
                                        .as_deref()
                                        .is_some_and(|m| m.eq_ignore_ascii_case("video/webm"))
                                    && within_sticker_bounds(width, height)
                                    && display_name
                                        .as_deref()
                                        .is_some_and(|n| is_sticker_filename(n, ".webm"));
                                let is_gif = !is_sticker
                                    && (raw_json_has_gif_flag(raw_json)
                                        || display_name.as_deref().is_some_and(|n| {
                                            let lower = n.to_ascii_lowercase();
                                            lower == "gif.mp4" || lower.ends_with(".gif.mp4")
                                        }));
                                let attachment = encode_source(&v.source).map(|source| MediaAttachment {
                                    source,
                                    thumbnail_source: info
                                        .and_then(|x| x.thumbnail_source.as_ref())
                                        .and_then(encode_source),
                                    thumbnail_mime: info
                                        .and_then(|x| x.thumbnail_info.as_deref())
                                        .and_then(|t| t.mimetype.clone()),
                                    mime,
                                    filename: display_name,
                                    size,
                                    width,
                                    height,
                                    duration_ms,
                                    is_animated: is_sticker || is_gif,
                                    is_gif,
                                    is_voice: false,
                                    waveform: None,
                                });
                                let formatted = if caption.is_some() {
                                    html_formatted(v.formatted.as_ref())
                                } else {
                                    None
                                };
                                (
                                    if is_sticker { "sticker" } else { "video" },
                                    if is_sticker { Some(v.body.clone()) } else { caption },
                                    formatted,
                                    attachment,
                                )
                            }
                            MessageType::Audio(a) => {
                                let info = a.info.as_deref();
                                let caption = media_caption(&a.body, a.filename.as_deref());
                                let display_name = a
                                    .filename
                                    .clone()
                                    .filter(|f| !f.trim().is_empty())
                                    .or_else(|| {
                                        (!a.body.trim().is_empty()).then(|| a.body.clone())
                                    });
                                let duration_ms = info
                                    .and_then(|x| x.duration)
                                    .and_then(|d| u64::try_from(d.as_millis()).ok());
                                let is_voice = raw_json_is_voice(raw_json);
                                let waveform = raw_json_waveform(raw_json);
                                let attachment = encode_source(&a.source).map(|source| MediaAttachment {
                                    source,
                                    thumbnail_source: None,
                                    thumbnail_mime: None,
                                    mime: info.and_then(|x| x.mimetype.clone()),
                                    filename: display_name,
                                    size: uint_to_u64(info.and_then(|x| x.size)),
                                    width: None,
                                    height: None,
                                    duration_ms,
                                    is_animated: false,
                                    is_gif: false,
                                    is_voice,
                                    waveform,
                                });
                                let formatted = if caption.is_some() {
                                    html_formatted(a.formatted.as_ref())
                                } else {
                                    None
                                };
                                ("audio", caption, formatted, attachment)
                            }
                            MessageType::File(f) => {
                                let info = f.info.as_deref();
                                let caption = media_caption(&f.body, f.filename.as_deref());
                                let display_name = f
                                    .filename
                                    .clone()
                                    .filter(|n| !n.trim().is_empty())
                                    .or_else(|| {
                                        (!f.body.trim().is_empty()).then(|| f.body.clone())
                                    });
                                let attachment = encode_source(&f.source).map(|source| MediaAttachment {
                                    source,
                                    thumbnail_source: info
                                        .and_then(|x| x.thumbnail_source.as_ref())
                                        .and_then(encode_source),
                                    thumbnail_mime: info
                                        .and_then(|x| x.thumbnail_info.as_deref())
                                        .and_then(|t| t.mimetype.clone()),
                                    mime: info.and_then(|x| x.mimetype.clone()),
                                    filename: display_name,
                                    size: uint_to_u64(info.and_then(|x| x.size)),
                                    width: None,
                                    height: None,
                                    duration_ms: None,
                                    is_animated: false,
                                    is_gif: false,
                                    is_voice: false,
                                    waveform: None,
                                });
                                let formatted = if caption.is_some() {
                                    html_formatted(f.formatted.as_ref())
                                } else {
                                    None
                                };
                                ("file", caption, formatted, attachment)
                            }
                            _ => ("unsupported", Some(msg.body().to_owned()), None, None),
                        };
                        (
                            kind,
                            body,
                            formatted_body,
                            media,
                            reply_to,
                            thread_summary,
                            msg.is_edited(),
                        )
                    }
                    MsgLikeKind::Redacted => ("redacted", None, None, None, None, None, false),
                    MsgLikeKind::Sticker(s) => {
                        let content = s.content();
                        let info = &content.info;
                        let mime = info.mimetype.clone();
                        let is_animated = is_animated_sticker_mime(mime.as_deref());
                        let media_source: MediaSource = content.source.clone().into();
                        let attachment = encode_source(&media_source).map(|source| MediaAttachment {
                            source,
                            thumbnail_source: info
                                .thumbnail_source
                                .as_ref()
                                .and_then(encode_source),
                            thumbnail_mime: info
                                .thumbnail_info
                                .as_deref()
                                .and_then(|t| t.mimetype.clone()),
                            mime,
                            filename: (!content.body.trim().is_empty())
                                .then(|| content.body.clone()),
                            size: uint_to_u64(info.size),
                            width: uint_to_u32(info.width),
                            height: uint_to_u32(info.height),
                            duration_ms: None,
                            is_animated,
                            is_gif: false,
                            is_voice: false,
                            waveform: None,
                        });
                        (
                            "sticker",
                            Some(content.body.clone()),
                            None,
                            attachment,
                            reply_to,
                            thread_summary,
                            false,
                        )
                    }
                    MsgLikeKind::Poll(p) => (
                        "unsupported",
                        Some(p.results().question.clone()),
                        None,
                        None,
                        reply_to,
                        thread_summary,
                        false,
                    ),
                    MsgLikeKind::UnableToDecrypt(_) => (
                        "unsupported",
                        Some("Unable to decrypt message".to_owned()),
                        None,
                        None,
                        reply_to,
                        thread_summary,
                        false,
                    ),
                    MsgLikeKind::Other(_) | MsgLikeKind::LiveLocation(_) => continue,
                }
            }
            _ => continue,
        };

        let event_id = ev
            .event_id()
            .map(|id| id.to_string())
            .unwrap_or_else(|| format!("local:{}", item.unique_id().0));

        let sender_name = match ev.sender_profile() {
            TimelineDetails::Ready(profile) => profile.display_name.clone(),
            _ => None,
        };

        let reactions: Vec<ReactionGroup> = ev
            .reactions()
            .iter()
            .filter(|(_, by_sender)| !by_sender.is_empty())
            .map(|(key, by_sender)| ReactionGroup {
                key: key.clone(),
                count: by_sender.len(),
                mine: by_sender.contains_key(own_user_id),
            })
            .collect();

        let mut read_by = Vec::new();
        for (reader_id, receipt) in ev.read_receipts() {
            if reader_id.as_str() == own_user_id.as_str() {
                continue;
            }
            let display_name = resolve_member_name(room, reader_id, &mut member_names).await;
            read_by.push(ReadReceipt {
                user_id: reader_id.to_string(),
                display_name,
                ts: receipt.ts.map(|t| u64::from(t.get()) as i64),
            });
        }

        let local_echo_id = ev.transaction_id().map(|t| t.to_string());
        let (send_state, send_error) = match ev.send_state() {
            Some(EventSendState::NotSentYet { .. }) => (
                Some(if queue_enabled { "sending" } else { "queued" }.to_owned()),
                None,
            ),
            Some(EventSendState::SendingFailed {
                error,
                is_recoverable,
            }) => (
                Some(if *is_recoverable { "queued" } else { "failed" }.to_owned()),
                Some(error.to_string()),
            ),
            Some(EventSendState::Sent { .. }) => (Some("sent".to_owned()), None),
            None => (None, None),
        };

        out.push(TimelineItem {
            event_id,
            sender: ev.sender().to_string(),
            sender_name,
            is_own: ev.is_own(),
            ts: u64::from(ev.timestamp().get()) as i64,
            kind: kind.to_owned(),
            body,
            formatted_body,
            media,
            reply_to,
            thread_summary,
            reactions,
            read_by,
            edited,
            local_echo_id,
            send_state,
            send_error,
        });
    }

    out
}
