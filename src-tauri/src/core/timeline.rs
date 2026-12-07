use std::{pin::pin, sync::Arc};

use futures_util::StreamExt;
use matrix_sdk::{
    ruma::events::room::message::MessageType,
    Room,
};
use matrix_sdk_ui::{
    eyeball_im::Vector,
    timeline::{
        EventSendState, MsgLikeKind, RoomExt, Timeline, TimelineDetails, TimelineItem as SdkItem,
        TimelineItemContent, TimelineItemKind,
    },
};
use tauri::{AppHandle, Emitter};
use tokio::task::JoinHandle;

use crate::dto::{TimelineItem, TimelineUpdateEvent};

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

pub async fn open_room_timeline(
    app: AppHandle,
    room: Room,
    initial_limit: u16,
) -> Result<(ActiveTimeline, Vec<TimelineItem>), String> {
    let room_id = room.room_id().to_string();
    let timeline = Arc::new(room.timeline().await.map_err(|e| e.to_string())?);

    let (initial_items, stream) = timeline.subscribe().await;
    let mut mapped = map_timeline_items(&initial_items);

    if mapped.len() < initial_limit as usize {
        let _ = timeline.paginate_backwards(initial_limit).await;
    }

    let (refreshed_items, stream) = if mapped.len() < initial_limit as usize {
        drop(stream);
        let (items, next_stream) = timeline.subscribe().await;
        mapped = map_timeline_items(&items);
        (items, next_stream)
    } else {
        (initial_items, stream)
    };

    let emit_room_id = room_id.clone();
    let watcher = tokio::spawn(async move {
        let mut items: Vector<Arc<SdkItem>> = refreshed_items;
        let mut stream = pin!(stream);

        while let Some(diffs) = stream.next().await {
            for diff in diffs {
                diff.apply(&mut items);
            }
            let payload = TimelineUpdateEvent {
                room_id: emit_room_id.clone(),
                items: map_timeline_items(&items),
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

pub fn map_timeline_items(items: &Vector<Arc<SdkItem>>) -> Vec<TimelineItem> {
    let mut out = Vec::with_capacity(items.len());

    for item in items.iter() {
        let TimelineItemKind::Event(ev) = item.kind() else {
            continue;
        };

        let (kind, body, edited) = match ev.content() {
            TimelineItemContent::MsgLike(msg_like) => match &msg_like.kind {
                MsgLikeKind::Message(msg) => {
                    let (kind, body) = match msg.msgtype() {
                        MessageType::Text(t) => ("text", Some(t.body.clone())),
                        MessageType::Notice(n) => ("notice", Some(n.body.clone())),
                        MessageType::Emote(e) => ("text", Some(format!("* {}", e.body))),
                        MessageType::Image(i) => ("image", Some(i.body.clone())),
                        MessageType::Video(v) => ("video", Some(v.body.clone())),
                        MessageType::Audio(a) => ("audio", Some(a.body.clone())),
                        MessageType::File(f) => ("file", Some(f.body.clone())),
                        _ => ("unsupported", Some(msg.body().to_owned())),
                    };
                    (kind, body, msg.is_edited())
                }
                MsgLikeKind::Redacted => ("redacted", None, false),
                MsgLikeKind::Sticker(s) => ("image", Some(s.content().body.clone()), false),
                MsgLikeKind::Poll(p) => ("unsupported", Some(p.results().question.clone()), false),
                MsgLikeKind::UnableToDecrypt(_) => {
                    ("unsupported", Some("Unable to decrypt message".to_owned()), false)
                }
                MsgLikeKind::Other(_) | MsgLikeKind::LiveLocation(_) => continue,
            },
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
            edited,
            send_state,
        });
    }

    out
}
