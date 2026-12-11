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
    pub is_pinned: bool,
    pub is_archived: bool,
    pub is_muted: bool,
    pub unread_count: u64,
    pub highlight_count: u64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_preview: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_ts: Option<i64>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RoomCapabilities {
    pub can_send_messages: bool,
    pub can_send_voice: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub voice_unsupported_reason: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_voice_duration_secs: Option<u32>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SearchHit {
    pub room_id: String,
    pub room_name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub room_avatar_url: Option<String>,
    pub event_id: String,
    pub network: Network,
    pub sender: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sender_name: Option<String>,
    pub ts: i64,
    pub preview: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rank: Option<f64>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SearchResponse {
    pub hits: Vec<SearchHit>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next_batch: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Folder {
    pub id: String,
    pub name: String,
    pub position: u32,
    pub rooms: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ReplyTo {
    pub event_id: String,
    pub sender: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sender_name: Option<String>,
    pub preview: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ReactionGroup {
    pub key: String,
    pub count: usize,
    pub mine: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ReadReceipt {
    pub user_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub display_name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ts: Option<i64>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TypingUser {
    pub user_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub display_name: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TypingUpdateEvent {
    pub room_id: String,
    pub users: Vec<TypingUser>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MediaAttachment {
    pub source: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub thumbnail_source: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub thumbnail_mime: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub mime: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub filename: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub size: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub width: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub height: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub duration_ms: Option<u64>,
    pub is_animated: bool,
    pub is_gif: bool,
    pub is_voice: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub waveform: Option<Vec<u16>>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ThreadSummaryDto {
    pub reply_count: u32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub latest_preview: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub latest_sender_name: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TimelineItem {
    pub event_id: String,
    pub sender: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sender_name: Option<String>,
    pub is_own: bool,
    pub ts: i64,
    pub kind: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub body: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub formatted_body: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub media: Option<MediaAttachment>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reply_to: Option<ReplyTo>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub thread_summary: Option<ThreadSummaryDto>,
    pub reactions: Vec<ReactionGroup>,
    pub read_by: Vec<ReadReceipt>,
    pub edited: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub local_echo_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub send_state: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub send_error: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TimelineUpdateEvent {
    pub room_id: String,
    pub items: Vec<TimelineItem>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ThreadUpdateEvent {
    pub room_id: String,
    pub root_event_id: String,
    pub items: Vec<TimelineItem>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SyncStateEvent {
    pub state: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub detail: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SessionExpiredEvent {
    pub soft_logout: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionFlow {
    pub id: String,
    pub name: String,
    pub description: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionLogin {
    pub id: String,
    pub name: String,
    pub state: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state_ts: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state_message: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub phone: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub username: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub display_name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub avatar_url: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionWhoami {
    pub network: Network,
    pub display_name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub bridge_bot: Option<String>,
    pub flows: Vec<ProvisionFlow>,
    pub logins: Vec<ProvisionLogin>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionInputField {
    pub id: String,
    pub field_type: String,
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pattern: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default_value: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub options: Option<Vec<String>>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionDisplayWait {
    pub wait_type: String,
    pub data: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image_url: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionStep {
    pub network: Network,
    pub process_id: String,
    pub step_id: String,
    pub step_type: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instructions: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub display_and_wait: Option<ProvisionDisplayWait>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub fields: Option<Vec<ProvisionInputField>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub completed_login_id: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProvisionStepEvent {
    pub network: Network,
    pub process_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub step: Option<ProvisionStep>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}
