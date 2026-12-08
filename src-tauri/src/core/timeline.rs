use std::{collections::HashSet, pin::pin, sync::Arc};

use futures_util::StreamExt;
use matrix_sdk::{
    ruma::{
        events::room::message::{FormattedBody, MessageFormat, MessageType},
        OwnedEventId, OwnedUserId, UserId,
    },
    Room,
};
use matrix_sdk_ui::{
    eyeball_im::Vector,
    timeline::{
        EmbeddedEvent, EventSendState, InReplyToDetails, MsgLikeKind, RoomExt, Timeline,
        TimelineDetails, TimelineItem as SdkItem, TimelineItemContent, TimelineItemKind,
    },
};
use tauri::{AppHandle, Emitter};
use tokio::task::JoinHandle;

use crate::dto::{ReactionGroup, ReplyTo, TimelineItem, TimelineUpdateEvent};

pub struct ActiveTimeline {
    pub room_id: String,
    pub timeline: Arc<Timeline>,
    pub watcher: JoinHandle<()>,
}

impl ActiveTimeline {
    pub fn abort(self) {
        self.watcher.abort();
    }
}

fn html_formatted(formatted: Option<&FormattedBody>) -> Option<String> {
    formatted
        .filter(|f| f.format == MessageFormat::Html && !f.body.trim().is_empty())
        .map(|f| f.body.clone())
}

fn summarize_embedded(embedded: &EmbeddedEvent) -> String {
    match &embedded.content {
        TimelineItemContent::MsgLike(msg_like) => match &msg_like.kind {
            MsgLikeKind::Message(msg) => match msg.msgtype() {
                MessageType::Text(t) => t.body.clone(),
                MessageType::Notice(n) => n.body.clone(),
                MessageType::Emote(e) => format!("* {}", e.body),
                MessageType::Image(_) => "Photo".to_owned(),
                MessageType::Video(_) => "Video".to_owned(),
                MessageType::Audio(_) => "Audio".to_owned(),
                MessageType::File(f) => {
                    if f.body.trim().is_empty() {
                        "File".to_owned()
                    } else {
                        f.body.clone()
                    }
                }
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

pub async fn open_room_timeline(
    app: AppHandle,
    room: Room,
    initial_limit: u16,
) -> Result<(ActiveTimeline, Vec<TimelineItem>), String> {
    let room_id = room.room_id().to_string();
    let own_user_id: OwnedUserId = room.own_user_id().to_owned();
    let timeline = Arc::new(room.timeline().await.map_err(|e| e.to_string())?);

    let (initial_items, stream) = timeline.subscribe().await;
    let mut mapped = map_timeline_items(&initial_items, &own_user_id);

    if mapped.len() < initial_limit as usize {
        let _ = timeline.paginate_backwards(initial_limit).await;
    }

    let (refreshed_items, stream) = if mapped.len() < initial_limit as usize {
        drop(stream);
        let (items, next_stream) = timeline.subscribe().await;
        mapped = map_timeline_items(&items, &own_user_id);
        (items, next_stream)
    } else {
        (initial_items, stream)
    };

    let mut requested_replies = HashSet::new();
    spawn_missing_reply_fetches(&timeline, &refreshed_items, &mut requested_replies);

    let emit_room_id = room_id.clone();
    let watcher_timeline = timeline.clone();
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
                items: map_timeline_items(&items, &own_user_id),
            };
            let _ = app.emit("timeline_items", payload);
        }
    });

    Ok((
        ActiveTimeline {
            room_id,
            timeline,
            watcher,
        },
        mapped,
    ))
}

pub fn map_timeline_items(items: &Vector<Arc<SdkItem>>, own_user_id: &UserId) -> Vec<TimelineItem> {
    let mut out = Vec::with_capacity(items.len());

    for item in items.iter() {
        let TimelineItemKind::Event(ev) = item.kind() else {
            continue;
        };

        let (kind, body, formatted_body, reply_to, edited) = match ev.content() {
            TimelineItemContent::MsgLike(msg_like) => {
                let reply_to = msg_like.in_reply_to.as_ref().map(map_reply_to);
                match &msg_like.kind {
                    MsgLikeKind::Message(msg) => {
                        let (kind, body, formatted_body) = match msg.msgtype() {
                            MessageType::Text(t) => {
                                ("text", Some(t.body.clone()), html_formatted(t.formatted.as_ref()))
                            }
                            MessageType::Notice(n) => (
                                "notice",
                                Some(n.body.clone()),
                                html_formatted(n.formatted.as_ref()),
                            ),
                            MessageType::Emote(e) => (
                                "text",
                                Some(format!("* {}", e.body)),
                                html_formatted(e.formatted.as_ref()).map(|h| format!("* {h}")),
                            ),
                            MessageType::Image(i) => ("image", Some(i.body.clone()), None),
                            MessageType::Video(v) => ("video", Some(v.body.clone()), None),
                            MessageType::Audio(a) => ("audio", Some(a.body.clone()), None),
                            MessageType::File(f) => ("file", Some(f.body.clone()), None),
                            _ => ("unsupported", Some(msg.body().to_owned()), None),
                        };
                        (kind, body, formatted_body, reply_to, msg.is_edited())
                    }
                    MsgLikeKind::Redacted => ("redacted", None, None, None, false),
                    MsgLikeKind::Sticker(s) => {
                        ("image", Some(s.content().body.clone()), None, reply_to, false)
                    }
                    MsgLikeKind::Poll(p) => (
                        "unsupported",
                        Some(p.results().question.clone()),
                        None,
                        reply_to,
                        false,
                    ),
                    MsgLikeKind::UnableToDecrypt(_) => (
                        "unsupported",
                        Some("Unable to decrypt message".to_owned()),
                        None,
                        reply_to,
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

        let send_state = ev.send_state().map(|s| match s {
            EventSendState::NotSentYet { .. } => "sending".to_owned(),
            EventSendState::SendingFailed { .. } => "failed".to_owned(),
            EventSendState::Sent { .. } => "sent".to_owned(),
        });

        out.push(TimelineItem {
            event_id,
            sender: ev.sender().to_string(),
            sender_name,
            is_own: ev.is_own(),
            ts: u64::from(ev.timestamp().get()) as i64,
            kind: kind.to_owned(),
            body,
            formatted_body,
            reply_to,
            reactions,
            edited,
            send_state,
        });
    }

    out
}
