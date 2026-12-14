use percent_encoding::{percent_decode_str, utf8_percent_encode, NON_ALPHANUMERIC};
use serde::{Deserialize, Serialize};

use crate::dto::{
    MediaAttachment, Network, ReactionGroup, ReadReceipt, ReplyTo, RoomSummary, SearchHit,
    TimelineItem, TypingUpdateEvent, TypingUser,
};

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
#[serde(default)]
pub struct EngineAccount {
    pub network: String,
    pub account: String,
    pub state: String,
    pub id: String,
    pub name: String,
    pub label: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineChat {
    pub id: String,
    pub network: String,
    pub account: String,
    pub account_label: String,
    pub name: String,
    pub is_group: bool,
    pub has_avatar: bool,
    pub is_pinned: bool,
    pub is_archived: bool,
    pub is_muted: bool,
    pub unread_count: u64,
    pub mention_count: u64,
    pub last_preview: String,
    pub last_ts: i64,
    pub last_message_id: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineMedia {
    pub mime: String,
    pub filename: String,
    pub size: u64,
    pub width: u32,
    pub height: u32,
    pub duration_ms: u64,
    pub has_thumbnail: bool,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineReplyTo {
    pub id: String,
    pub sender_name: String,
    pub preview: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineReaction {
    pub key: String,
    pub count: usize,
    pub mine: bool,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineMessage {
    pub id: String,
    pub chat_id: String,
    pub sender_id: String,
    pub sender_name: String,
    pub from_me: bool,
    pub ts: i64,
    pub kind: String,
    pub text: String,
    pub media: Option<EngineMedia>,
    pub reply_to: Option<EngineReplyTo>,
    pub reactions: Vec<EngineReaction>,
    pub edited: bool,
    pub status: String,
    pub error: String,
    pub client_id: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineSearchHit {
    pub chat_id: String,
    pub chat_name: String,
    pub network: String,
    pub message: EngineMessage,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineTypingUser {
    pub id: String,
    pub name: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineTypingEvent {
    pub chat_id: String,
    pub users: Vec<EngineTypingUser>,
}

#[derive(Debug, Clone, Deserialize, Default)]
#[serde(default)]
pub struct EngineMediaPath {
    pub path: String,
    pub mime: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum MediaSourceTarget {
    Avatar { chat_id: String },
    Media { chat_id: String, msg_id: String },
    Thumb { chat_id: String, msg_id: String },
}

fn non_empty(value: String) -> Option<String> {
    if value.trim().is_empty() {
        None
    } else {
        Some(value)
    }
}

fn non_empty_str(value: &str) -> Option<&str> {
    if value.trim().is_empty() {
        None
    } else {
        Some(value)
    }
}

pub fn network_from_chat(network: &str, chat_id: &str) -> Network {
    if network.eq_ignore_ascii_case("whatsapp") || chat_id.starts_with("wa:") {
        Network::Whatsapp
    } else if network.eq_ignore_ascii_case("telegram") || chat_id.starts_with("tg:") {
        Network::Telegram
    } else if network.eq_ignore_ascii_case("discord") || chat_id.starts_with("dc:") {
        Network::Discord
    } else {
        Network::Whatsapp
    }
}

pub fn encode_avatar_source(chat_id: &str) -> String {
    let enc = utf8_percent_encode(chat_id, NON_ALPHANUMERIC);
    format!("meld-media://avatar/{enc}")
}

pub fn encode_media_source(chat_id: &str, msg_id: &str) -> String {
    let enc_chat = utf8_percent_encode(chat_id, NON_ALPHANUMERIC);
    let enc_msg = utf8_percent_encode(msg_id, NON_ALPHANUMERIC);
    format!("meld-media://media/{enc_chat}/{enc_msg}")
}

pub fn encode_thumb_source(chat_id: &str, msg_id: &str) -> String {
    let enc_chat = utf8_percent_encode(chat_id, NON_ALPHANUMERIC);
    let enc_msg = utf8_percent_encode(msg_id, NON_ALPHANUMERIC);
    format!("meld-media://thumb/{enc_chat}/{enc_msg}")
}

pub fn decode_media_source(source: &str) -> Result<MediaSourceTarget, String> {
    let trimmed = source.trim();
    let rest = trimmed
        .strip_prefix("meld-media://")
        .ok_or_else(|| "invalid media source".to_owned())?;
    if let Some(enc_chat) = rest.strip_prefix("avatar/") {
        let chat_id = percent_decode_str(enc_chat).decode_utf8_lossy().into_owned();
        if chat_id.trim().is_empty() {
            return Err("invalid avatar source".to_owned());
        }
        return Ok(MediaSourceTarget::Avatar { chat_id });
    }
    if let Some(tail) = rest.strip_prefix("media/") {
        let (enc_chat, enc_msg) = tail
            .split_once('/')
            .ok_or_else(|| "invalid media source".to_owned())?;
        let chat_id = percent_decode_str(enc_chat).decode_utf8_lossy().into_owned();
        let msg_id = percent_decode_str(enc_msg).decode_utf8_lossy().into_owned();
        if chat_id.trim().is_empty() || msg_id.trim().is_empty() {
            return Err("invalid media source".to_owned());
        }
        return Ok(MediaSourceTarget::Media { chat_id, msg_id });
    }
    if let Some(tail) = rest.strip_prefix("thumb/") {
        let (enc_chat, enc_msg) = tail
            .split_once('/')
            .ok_or_else(|| "invalid thumbnail source".to_owned())?;
        let chat_id = percent_decode_str(enc_chat).decode_utf8_lossy().into_owned();
        let msg_id = percent_decode_str(enc_msg).decode_utf8_lossy().into_owned();
        if chat_id.trim().is_empty() || msg_id.trim().is_empty() {
            return Err("invalid thumbnail source".to_owned());
        }
        return Ok(MediaSourceTarget::Thumb { chat_id, msg_id });
    }
    Err("invalid media source".to_owned())
}

pub fn map_chat(chat: EngineChat) -> RoomSummary {
    let network = network_from_chat(&chat.network, &chat.id);
    let name = if chat.name.trim().is_empty() {
        chat.id.clone()
    } else {
        chat.name
    };
    let avatar_url = if chat.has_avatar {
        Some(encode_avatar_source(&chat.id))
    } else {
        None
    };
    RoomSummary {
        room_id: chat.id,
        name,
        avatar_url,
        network,
        account: chat.account,
        account_label: chat.account_label,
        is_dm: !chat.is_group,
        is_pinned: chat.is_pinned,
        is_archived: chat.is_archived,
        is_muted: chat.is_muted,
        unread_count: chat.unread_count,
        highlight_count: chat.mention_count,
        last_preview: non_empty(chat.last_preview),
        last_ts: (chat.last_ts > 0).then_some(chat.last_ts),
    }
}

pub fn sort_room_summaries(summaries: &mut [RoomSummary]) {
    summaries.sort_by(|a, b| {
        b.is_pinned
            .cmp(&a.is_pinned)
            .then_with(|| b.last_ts.cmp(&a.last_ts))
            .then_with(|| a.name.cmp(&b.name))
    });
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

fn build_media(msg: &EngineMessage, engine_kind: &str) -> Option<MediaAttachment> {
    if msg.media.is_none() && msg.id.trim().is_empty() {
        return None;
    }
    let m = msg.media.clone().unwrap_or_default();
    let has_remote_id = !msg.id.trim().is_empty();
    let source = if has_remote_id {
        encode_media_source(&msg.chat_id, &msg.id)
    } else {
        String::new()
    };
    let thumbnail_source = if m.has_thumbnail && has_remote_id {
        Some(encode_thumb_source(&msg.chat_id, &msg.id))
    } else {
        None
    };
    let thumbnail_mime = thumbnail_source.as_ref().map(|_| "image/jpeg".to_owned());
    let mime = non_empty(m.mime).or_else(|| {
        if engine_kind == "voice" {
            Some("audio/ogg".to_owned())
        } else {
            None
        }
    });
    let mime_lower = mime.as_deref().map(str::to_ascii_lowercase);
    let is_gif = mime_lower.as_deref() == Some("image/gif");
    let is_animated = is_gif
        || mime_lower.as_deref() == Some("image/apng")
        || (engine_kind == "sticker" && is_animated_sticker_mime(mime.as_deref()));

    Some(MediaAttachment {
        source,
        thumbnail_source,
        thumbnail_mime,
        mime,
        filename: non_empty(m.filename),
        size: (m.size > 0).then_some(m.size),
        width: (m.width > 0).then_some(m.width),
        height: (m.height > 0).then_some(m.height),
        duration_ms: (m.duration_ms > 0).then_some(m.duration_ms),
        is_animated,
        is_gif,
        is_voice: engine_kind == "voice",
        waveform: None,
    })
}

pub fn map_message(msg: EngineMessage) -> TimelineItem {
    let is_pending_or_failed = matches!(msg.status.as_str(), "pending" | "failed");
    let event_id = if is_pending_or_failed || msg.id.trim().is_empty() {
        let local_key = non_empty_str(&msg.client_id).unwrap_or(msg.id.as_str());
        format!("local:{local_key}")
    } else {
        msg.id.clone()
    };

    let send_state = match msg.status.as_str() {
        "pending" => Some("sending".to_owned()),
        "failed" => Some("failed".to_owned()),
        "sent" | "delivered" | "read" => Some("sent".to_owned()),
        _ => None,
    };
    let mut send_error = if msg.status == "failed" {
        non_empty(msg.error.clone())
    } else {
        None
    };
    if send_error.is_none() && msg.status == "pending" && !msg.error.is_empty() {
        send_error = non_empty(msg.error.clone());
    }
    let local_echo_id = if is_pending_or_failed {
        non_empty(msg.client_id.clone()).or_else(|| non_empty(msg.id.clone()))
    } else {
        non_empty(msg.client_id.clone())
    };
    let read_by = if msg.from_me && msg.status == "read" {
        vec![ReadReceipt {
            user_id: "peer".to_owned(),
            display_name: None,
            ts: None,
        }]
    } else {
        Vec::new()
    };

    let engine_kind = msg.kind.as_str();
    let is_deleted = engine_kind == "deleted";
    let (kind, body, media) = match engine_kind {
        "text" => ("text", non_empty(msg.text.clone()), None),
        "image" => ("image", non_empty(msg.text.clone()), build_media(&msg, "image")),
        "video" => ("video", non_empty(msg.text.clone()), build_media(&msg, "video")),
        "audio" => ("audio", non_empty(msg.text.clone()), build_media(&msg, "audio")),
        "voice" => ("audio", non_empty(msg.text.clone()), build_media(&msg, "voice")),
        "file" => ("file", non_empty(msg.text.clone()), build_media(&msg, "file")),
        "sticker" => (
            "sticker",
            non_empty(msg.text.clone()),
            build_media(&msg, "sticker"),
        ),
        "deleted" => ("redacted", None, None),
        "location" => {
            if msg.text.trim().is_empty() {
                ("unsupported", Some("Location".to_owned()), None)
            } else {
                ("text", Some(msg.text.clone()), None)
            }
        }
        _ => ("unsupported", non_empty(msg.text.clone()), None),
    };

    let reply_to = if is_deleted {
        None
    } else {
        msg.reply_to.map(|r| ReplyTo {
            event_id: r.id,
            sender: r.sender_name.clone(),
            sender_name: non_empty(r.sender_name),
            preview: if r.preview.trim().is_empty() {
                "Original message".to_owned()
            } else {
                r.preview
            },
        })
    };

    let reactions = if is_deleted {
        Vec::new()
    } else {
        msg.reactions
            .into_iter()
            .filter(|r| !r.key.is_empty() && r.count > 0)
            .map(|r| ReactionGroup {
                key: r.key,
                count: r.count,
                mine: r.mine,
            })
            .collect()
    };

    TimelineItem {
        event_id,
        sender: msg.sender_id,
        sender_name: non_empty(msg.sender_name),
        is_own: msg.from_me,
        ts: msg.ts,
        kind: kind.to_owned(),
        body,
        formatted_body: None,
        media,
        reply_to,
        thread_summary: None,
        reactions,
        read_by,
        edited: !is_deleted && msg.edited,
        local_echo_id,
        send_state,
        send_error,
    }
}

fn search_preview(msg: &EngineMessage) -> String {
    if !msg.text.trim().is_empty() {
        return msg.text.trim().to_owned();
    }
    if let Some(media) = &msg.media
        && !media.filename.trim().is_empty()
    {
        return media.filename.trim().to_owned();
    }
    match msg.kind.as_str() {
        "image" => "Photo".to_owned(),
        "video" => "Video".to_owned(),
        "voice" => "Voice note".to_owned(),
        "audio" => "Audio".to_owned(),
        "file" => "File".to_owned(),
        "sticker" => "Sticker".to_owned(),
        "location" => "Location".to_owned(),
        _ => "Message".to_owned(),
    }
}

pub fn map_search_hit(hit: EngineSearchHit, has_avatar: Option<bool>) -> SearchHit {
    let network = network_from_chat(&hit.network, &hit.chat_id);
    let room_name = if hit.chat_name.trim().is_empty() {
        hit.chat_id.clone()
    } else {
        hit.chat_name
    };
    let room_avatar_url = if has_avatar.unwrap_or(false) {
        Some(encode_avatar_source(&hit.chat_id))
    } else {
        None
    };
    let preview = search_preview(&hit.message);
    SearchHit {
        room_id: hit.chat_id,
        room_name,
        room_avatar_url,
        event_id: hit.message.id,
        network,
        sender: hit.message.sender_id,
        sender_name: non_empty(hit.message.sender_name),
        ts: hit.message.ts,
        preview,
        rank: None,
    }
}

pub fn map_typing_event(ev: EngineTypingEvent) -> TypingUpdateEvent {
    TypingUpdateEvent {
        room_id: ev.chat_id,
        users: ev
            .users
            .into_iter()
            .map(|u| TypingUser {
                user_id: u.id,
                display_name: non_empty(u.name),
            })
            .collect(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn maps_whatsapp_dm_and_telegram_group_chats() {
        let wa = map_chat(EngineChat {
            id: "wa:15551234567@s.whatsapp.net".to_owned(),
            network: "whatsapp".to_owned(),
            account: "wa1".to_owned(),
            account_label: "WhatsApp · 15551234567".to_owned(),
            name: "Alice".to_owned(),
            is_group: false,
            has_avatar: true,
            is_pinned: true,
            is_archived: false,
            is_muted: true,
            unread_count: 3,
            mention_count: 1,
            last_preview: "Hey there".to_owned(),
            last_ts: 1_700_000_000_000,
            last_message_id: "3EB0ABC".to_owned(),
        });

        assert_eq!(wa.room_id, "wa:15551234567@s.whatsapp.net");
        assert_eq!(wa.network, Network::Whatsapp);
        assert_eq!(wa.account, "wa1");
        assert_eq!(wa.account_label, "WhatsApp · 15551234567");
        assert!(wa.is_dm);
        assert!(wa.is_pinned);
        assert!(!wa.is_archived);
        assert!(wa.is_muted);
        assert_eq!(wa.unread_count, 3);
        assert_eq!(wa.highlight_count, 1);
        assert_eq!(wa.last_preview.as_deref(), Some("Hey there"));
        assert_eq!(wa.last_ts, Some(1_700_000_000_000));
        let avatar = wa.avatar_url.expect("avatar_url");
        assert!(avatar.starts_with("meld-media://avatar/"));
        assert_eq!(
            decode_media_source(&avatar).expect("decode avatar"),
            MediaSourceTarget::Avatar {
                chat_id: "wa:15551234567@s.whatsapp.net".to_owned()
            }
        );

        let tg = map_chat(EngineChat {
            id: "tg:chat:42".to_owned(),
            network: String::new(),
            account: String::new(),
            account_label: "Telegram".to_owned(),
            name: String::new(),
            is_group: true,
            has_avatar: false,
            is_pinned: false,
            is_archived: true,
            is_muted: false,
            unread_count: 0,
            mention_count: 0,
            last_preview: String::new(),
            last_ts: 0,
            last_message_id: String::new(),
        });

        assert_eq!(tg.network, Network::Telegram);
        assert_eq!(tg.name, "tg:chat:42");
        assert!(tg.account.is_empty());
        assert_eq!(tg.account_label, "Telegram");
        assert!(!tg.is_dm);
        assert!(tg.is_archived);
        assert!(tg.avatar_url.is_none());
        assert!(tg.last_preview.is_none());
        assert!(tg.last_ts.is_none());
    }

    #[test]
    fn maps_message_kinds_and_media_sources() {
        let img = map_message(EngineMessage {
            id: "msg-1".to_owned(),
            chat_id: "tg:user:99".to_owned(),
            sender_id: "tg:user:99".to_owned(),
            sender_name: "Bob".to_owned(),
            from_me: false,
            ts: 1_700_000_001_000,
            kind: "image".to_owned(),
            text: "look at this".to_owned(),
            media: Some(EngineMedia {
                mime: "image/gif".to_owned(),
                filename: "anim.gif".to_owned(),
                size: 1024,
                width: 320,
                height: 240,
                duration_ms: 0,
                has_thumbnail: true,
            }),
            ..Default::default()
        });

        assert_eq!(img.event_id, "msg-1");
        assert_eq!(img.kind, "image");
        assert_eq!(img.body.as_deref(), Some("look at this"));
        let media = img.media.expect("image media");
        assert!(media.is_gif);
        assert!(media.is_animated);
        assert!(!media.is_voice);
        assert_eq!(media.width, Some(320));
        assert_eq!(media.height, Some(240));
        assert_eq!(
            decode_media_source(&media.source).expect("decode media"),
            MediaSourceTarget::Media {
                chat_id: "tg:user:99".to_owned(),
                msg_id: "msg-1".to_owned(),
            }
        );
        assert_eq!(
            decode_media_source(media.thumbnail_source.as_deref().expect("thumb"))
                .expect("decode thumb"),
            MediaSourceTarget::Thumb {
                chat_id: "tg:user:99".to_owned(),
                msg_id: "msg-1".to_owned(),
            }
        );

        let voice = map_message(EngineMessage {
            id: "msg-2".to_owned(),
            chat_id: "wa:123@s.whatsapp.net".to_owned(),
            sender_id: "me".to_owned(),
            from_me: true,
            ts: 1_700_000_002_000,
            kind: "voice".to_owned(),
            media: Some(EngineMedia {
                mime: "audio/ogg; codecs=opus".to_owned(),
                filename: "voice.ogg".to_owned(),
                size: 4096,
                duration_ms: 3500,
                ..Default::default()
            }),
            status: "delivered".to_owned(),
            ..Default::default()
        });

        assert_eq!(voice.kind, "audio");
        assert_eq!(voice.send_state.as_deref(), Some("sent"));
        let voice_media = voice.media.expect("voice media");
        assert!(voice_media.is_voice);
        assert_eq!(voice_media.duration_ms, Some(3500));

        let sticker = map_message(EngineMessage {
            id: "msg-3".to_owned(),
            chat_id: "tg:user:99".to_owned(),
            kind: "sticker".to_owned(),
            media: Some(EngineMedia {
                mime: "image/webp".to_owned(),
                width: 512,
                height: 512,
                ..Default::default()
            }),
            ..Default::default()
        });
        assert_eq!(sticker.kind, "sticker");
        assert!(sticker.media.expect("sticker media").is_animated);

        let deleted = map_message(EngineMessage {
            id: "msg-4".to_owned(),
            chat_id: "tg:user:99".to_owned(),
            kind: "deleted".to_owned(),
            text: "old".to_owned(),
            edited: true,
            reactions: vec![EngineReaction {
                key: "👍".to_owned(),
                count: 1,
                mine: true,
            }],
            reply_to: Some(EngineReplyTo {
                id: "msg-0".to_owned(),
                sender_name: "Alice".to_owned(),
                preview: "hi".to_owned(),
            }),
            ..Default::default()
        });
        assert_eq!(deleted.kind, "redacted");
        assert!(deleted.body.is_none());
        assert!(deleted.reply_to.is_none());
        assert!(deleted.reactions.is_empty());
        assert!(!deleted.edited);

        let unsupported = map_message(EngineMessage {
            id: "msg-5".to_owned(),
            chat_id: "tg:user:99".to_owned(),
            kind: "unsupported".to_owned(),
            text: "Poll".to_owned(),
            ..Default::default()
        });
        assert_eq!(unsupported.kind, "unsupported");
        assert_eq!(unsupported.body.as_deref(), Some("Poll"));
    }

    #[test]
    fn maps_status_reactions_and_reply() {
        let pending = map_message(EngineMessage {
            id: String::new(),
            chat_id: "wa:123@s.whatsapp.net".to_owned(),
            from_me: true,
            ts: 100,
            kind: "text".to_owned(),
            text: "sending...".to_owned(),
            status: "pending".to_owned(),
            client_id: "c-1".to_owned(),
            ..Default::default()
        });
        assert_eq!(pending.event_id, "local:c-1");
        assert_eq!(pending.local_echo_id.as_deref(), Some("c-1"));
        assert_eq!(pending.send_state.as_deref(), Some("sending"));
        assert!(pending.read_by.is_empty());

        let failed = map_message(EngineMessage {
            id: String::new(),
            chat_id: "wa:123@s.whatsapp.net".to_owned(),
            from_me: true,
            ts: 101,
            kind: "text".to_owned(),
            text: "oops".to_owned(),
            status: "failed".to_owned(),
            error: "network timeout".to_owned(),
            client_id: "c-2".to_owned(),
            ..Default::default()
        });
        assert_eq!(failed.event_id, "local:c-2");
        assert_eq!(failed.local_echo_id.as_deref(), Some("c-2"));
        assert_eq!(failed.send_state.as_deref(), Some("failed"));
        assert_eq!(failed.send_error.as_deref(), Some("network timeout"));

        let read_reply = map_message(EngineMessage {
            id: "999".to_owned(),
            chat_id: "tg:user:7".to_owned(),
            sender_id: "me".to_owned(),
            from_me: true,
            ts: 200,
            kind: "text".to_owned(),
            text: "edited reply".to_owned(),
            edited: true,
            status: "read".to_owned(),
            client_id: "c-3".to_owned(),
            reply_to: Some(EngineReplyTo {
                id: "998".to_owned(),
                sender_name: "Bob".to_owned(),
                preview: "original".to_owned(),
            }),
            reactions: vec![
                EngineReaction {
                    key: "🔥".to_owned(),
                    count: 2,
                    mine: true,
                },
                EngineReaction {
                    key: "".to_owned(),
                    count: 1,
                    mine: false,
                },
            ],
            ..Default::default()
        });
        assert_eq!(read_reply.event_id, "999");
        assert_eq!(read_reply.send_state.as_deref(), Some("sent"));
        assert_eq!(read_reply.read_by.len(), 1);
        assert!(read_reply.edited);
        assert_eq!(read_reply.local_echo_id.as_deref(), Some("c-3"));
        let reply = read_reply.reply_to.expect("reply_to");
        assert_eq!(reply.event_id, "998");
        assert_eq!(reply.sender_name.as_deref(), Some("Bob"));
        assert_eq!(reply.preview, "original");
        assert_eq!(read_reply.reactions.len(), 1);
        assert_eq!(read_reply.reactions[0].key, "🔥");
        assert_eq!(read_reply.reactions[0].count, 2);
        assert!(read_reply.reactions[0].mine);
    }
}
