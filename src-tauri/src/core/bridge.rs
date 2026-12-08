use std::{collections::HashMap, path::Path};

use matrix_sdk::{
    deserialized_responses::RawAnySyncOrStrippedState,
    ruma::{
        api::client::state::{get_state_event_for_key, get_state_events},
        events::{MessageLikeEventType, StateEventType},
    },
    Client, Room,
};
use serde_json::Value;

use crate::dto::{Network, RoomCapabilities};

use super::voice::VOICE_MIME_STR;

pub fn load_bridge_cache(path: &Path) -> HashMap<String, Network> {
    match std::fs::read(path) {
        Ok(bytes) => serde_json::from_slice(&bytes).unwrap_or_default(),
        Err(_) => HashMap::new(),
    }
}

pub fn save_bridge_cache(path: &Path, cache: &HashMap<String, Network>) {
    if let Some(parent) = path.parent() {
        let _ = std::fs::create_dir_all(parent);
    }
    if let Ok(bytes) = serde_json::to_vec(cache) {
        let _ = std::fs::write(path, bytes);
    }
}

pub async fn probe_room_network(client: &Client, room: &Room) -> Option<Network> {
    if let Some(network) = probe_local_bridge(room).await {
        return Some(network);
    }

    let request = get_state_events::v3::Request::new(room.room_id().to_owned());
    let response = client.send(request).await.ok()?;

    for raw in response.room_state {
        if let Ok(val) = serde_json::from_str::<Value>(raw.json().get()) {
            let event_type = val.get("type").and_then(|v| v.as_str());
            if matches!(event_type, Some("m.bridge" | "uk.half-shot.bridge")) {
                return Some(network_from_event_value(&val));
            }
        }
    }

    Some(Network::Matrix)
}

async fn probe_local_bridge(room: &Room) -> Option<Network> {
    for event_type in ["m.bridge", "uk.half-shot.bridge"] {
        if let Ok(events) = room.get_state_events(StateEventType::from(event_type)).await {
            if let Some(first) = events.first() {
                let raw_json = match first {
                    RawAnySyncOrStrippedState::Sync(r) => r.json().get(),
                    RawAnySyncOrStrippedState::Stripped(r) => r.json().get(),
                };
                if let Ok(val) = serde_json::from_str::<Value>(raw_json) {
                    return Some(network_from_event_value(&val));
                }
                return Some(Network::Matrix);
            }
        }
    }
    None
}

fn network_from_event_value(val: &Value) -> Network {
    let protocol_id = val
        .get("content")
        .and_then(|c| c.get("protocol"))
        .and_then(|p| p.get("id"))
        .and_then(|id| id.as_str());

    match protocol_id {
        Some(id) if id.eq_ignore_ascii_case("whatsapp") => Network::Whatsapp,
        Some(id) if id.eq_ignore_ascii_case("telegram") => Network::Telegram,
        Some(id) if id.eq_ignore_ascii_case("discord") => Network::Discord,
        _ => Network::Matrix,
    }
}

fn network_display_name(network: Network) -> &'static str {
    match network {
        Network::Whatsapp => "WhatsApp",
        Network::Telegram => "Telegram",
        Network::Discord => "Discord",
        Network::Matrix => "Matrix",
    }
}

fn lookup_mime_support_level(mime_types: &serde_json::Map<String, Value>, target: &str) -> i64 {
    if let Some(level) = mime_types.get(target).and_then(Value::as_i64) {
        return level;
    }
    let plain = target.split(';').next().unwrap_or(target).trim();
    if plain != target
        && let Some(level) = mime_types.get(plain).and_then(Value::as_i64)
    {
        return level;
    }
    if let Some((main_type, _)) = plain.split_once('/') {
        let wildcard = format!("{main_type}/*");
        if let Some(level) = mime_types.get(&wildcard).and_then(Value::as_i64) {
            return level;
        }
    }
    if let Some(level) = mime_types.get("*/*").and_then(Value::as_i64) {
        return level;
    }
    -2
}

async fn read_room_features_content(
    client: &Client,
    room: &Room,
    network: Network,
) -> Option<Value> {
    let event_type = StateEventType::from("com.beeper.room_features");
    if let Ok(Some(raw_state)) = room.get_state_event(event_type.clone(), "").await {
        let raw_json = match &raw_state {
            RawAnySyncOrStrippedState::Sync(r) => r.json().get(),
            RawAnySyncOrStrippedState::Stripped(r) => r.json().get(),
        };
        if let Ok(val) = serde_json::from_str::<Value>(raw_json) {
            return val.get("content").cloned().or(Some(val));
        }
    }

    if network == Network::Matrix {
        return None;
    }

    let request = get_state_event_for_key::v3::Request::new(
        room.room_id().to_owned(),
        event_type,
        String::new(),
    );
    let response = client.send(request).await.ok()?;
    let val = serde_json::from_str::<Value>(response.event_or_content.get()).ok()?;
    val.get("content").cloned().or(Some(val))
}

pub async fn probe_room_capabilities(
    client: &Client,
    room: &Room,
    network: Network,
) -> RoomCapabilities {
    if let Ok(power_levels) = room.power_levels().await
        && !power_levels.user_can_send_message(room.own_user_id(), MessageLikeEventType::RoomMessage)
    {
        return RoomCapabilities {
            can_send_messages: false,
            can_send_voice: false,
            voice_unsupported_reason: Some("You cannot send messages in this chat.".to_owned()),
            max_voice_duration_secs: None,
        };
    }

    if let Some(features) = read_room_features_content(client, room, network).await {
        if let Some(files) = features.get("file").and_then(Value::as_object) {
            let Some(voice_caps) = files.get("org.matrix.msc3245.voice") else {
                return RoomCapabilities {
                    can_send_messages: true,
                    can_send_voice: false,
                    voice_unsupported_reason: Some(format!(
                        "{} does not support voice notes in this chat.",
                        network_display_name(network)
                    )),
                    max_voice_duration_secs: None,
                };
            };

            if let Some(mime_types) = voice_caps.get("mime_types").and_then(Value::as_object) {
                let level = lookup_mime_support_level(mime_types, VOICE_MIME_STR);
                if level <= -2 {
                    return RoomCapabilities {
                        can_send_messages: true,
                        can_send_voice: false,
                        voice_unsupported_reason: Some(format!(
                            "{} does not support voice notes in this format.",
                            network_display_name(network)
                        )),
                        max_voice_duration_secs: None,
                    };
                }
            }

            let max_voice_duration_secs = voice_caps
                .get("max_duration")
                .and_then(Value::as_u64)
                .and_then(|v| u32::try_from(v).ok())
                .filter(|v| *v > 0);

            return RoomCapabilities {
                can_send_messages: true,
                can_send_voice: true,
                voice_unsupported_reason: None,
                max_voice_duration_secs,
            };
        }
    }

    if network == Network::Discord {
        return RoomCapabilities {
            can_send_messages: true,
            can_send_voice: false,
            voice_unsupported_reason: Some(
                "Discord does not support voice notes through this bridge.".to_owned(),
            ),
            max_voice_duration_secs: None,
        };
    }

    RoomCapabilities {
        can_send_messages: true,
        can_send_voice: true,
        voice_unsupported_reason: None,
        max_voice_duration_secs: None,
    }
}
