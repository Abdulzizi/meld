use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Network {
    Matrix,
    Whatsapp,
    Telegram,
    Discord,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Session {
    pub homeserver_url: String,
    pub user_id: String,
    pub device_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RoomSummary {
    pub room_id: String,
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub avatar_url: Option<String>,
    pub network: Network,
    pub is_dm: bool,
    pub unread_count: u64,
    pub highlight_count: u64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_preview: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_ts: Option<i64>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SyncStateEvent {
    pub state: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub detail: Option<String>,
}
