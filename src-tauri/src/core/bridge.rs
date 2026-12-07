use std::{collections::HashMap, path::Path};

use matrix_sdk::{
    deserialized_responses::RawAnySyncOrStrippedState,
    ruma::{api::client::state::get_state_events, events::StateEventType},
    Client, Room,
};
use serde_json::Value;

use crate::dto::Network;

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
