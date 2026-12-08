use std::{collections::HashMap, time::Duration};

use percent_encoding::{utf8_percent_encode, NON_ALPHANUMERIC};
use reqwest::{Client, Method, StatusCode};
use serde::Deserialize;
use serde_json::{json, Value};

use crate::dto::{
    Network, ProvisionDisplayWait, ProvisionFlow, ProvisionInputField, ProvisionLogin,
    ProvisionStep, ProvisionWhoami,
};

const SHORT_TIMEOUT: Duration = Duration::from_secs(20);
const WAIT_TIMEOUT: Duration = Duration::from_secs(150);

#[derive(Clone)]
pub struct ProvisionAuth {
    pub homeserver_url: String,
    pub user_id: String,
    pub access_token: String,
}

#[derive(Deserialize)]
struct RawError {
    errcode: Option<String>,
    error: Option<String>,
}

#[derive(Deserialize)]
struct RawFlow {
    id: String,
    #[serde(default)]
    name: String,
    #[serde(default)]
    description: String,
}

#[derive(Deserialize)]
struct RawFlowsResp {
    #[serde(default)]
    flows: Vec<RawFlow>,
}

#[derive(Deserialize)]
struct RawNetwork {
    #[serde(default)]
    displayname: String,
}

#[derive(Deserialize)]
struct RawLoginState {
    state_event: Option<String>,
    timestamp: Option<i64>,
    error: Option<String>,
    message: Option<String>,
    reason: Option<String>,
}

#[derive(Deserialize)]
struct RawLoginProfile {
    phone: Option<String>,
    username: Option<String>,
    name: Option<String>,
    avatar: Option<String>,
}

#[derive(Deserialize)]
struct RawLogin {
    id: String,
    #[serde(default)]
    name: String,
    state_event: Option<String>,
    state_ts: Option<i64>,
    state: Option<RawLoginState>,
    profile: Option<RawLoginProfile>,
}

#[derive(Deserialize)]
struct RawWhoami {
    network: Option<RawNetwork>,
    bridge_bot: Option<String>,
    #[serde(default)]
    login_flows: Vec<RawFlow>,
    #[serde(default)]
    logins: Vec<RawLogin>,
}

#[derive(Deserialize)]
struct RawDisplayWait {
    #[serde(rename = "type", default)]
    wait_type: String,
    #[serde(default)]
    data: String,
    image_url: Option<String>,
}

#[derive(Deserialize)]
struct RawInputField {
    id: String,
    #[serde(rename = "type", default)]
    field_type: String,
    #[serde(default)]
    name: String,
    description: Option<String>,
    pattern: Option<String>,
    default_value: Option<String>,
    options: Option<Vec<String>>,
}

#[derive(Deserialize)]
struct RawUserInput {
    #[serde(default)]
    fields: Vec<RawInputField>,
}

#[derive(Deserialize)]
struct RawComplete {
    user_login_id: Option<String>,
}

#[derive(Deserialize)]
struct RawStep {
    login_id: Option<String>,
    #[serde(default)]
    step_id: String,
    #[serde(rename = "type", default)]
    step_type: String,
    instructions: Option<String>,
    display_and_wait: Option<RawDisplayWait>,
    user_input: Option<RawUserInput>,
    complete: Option<RawComplete>,
}

pub fn network_prefix(network: Network) -> Result<&'static str, String> {
    match network {
        Network::Whatsapp => Ok("wa"),
        Network::Telegram => Ok("tg"),
        Network::Discord => Err("Discord bridge provisioning is currently on hold.".to_owned()),
        Network::Matrix => Err("Matrix does not use bridge provisioning.".to_owned()),
    }
}

fn default_network_label(network: Network) -> &'static str {
    match network {
        Network::Whatsapp => "WhatsApp",
        Network::Telegram => "Telegram",
        Network::Discord => "Discord",
        Network::Matrix => "Matrix",
    }
}

fn encode_part(value: &str) -> String {
    utf8_percent_encode(value, NON_ALPHANUMERIC).to_string()
}

fn build_url(auth: &ProvisionAuth, network: Network, path: &str) -> Result<String, String> {
    let prefix = network_prefix(network)?;
    let base = auth.homeserver_url.trim_end_matches('/');
    let encoded_uid = encode_part(&auth.user_id);
    Ok(format!(
        "{base}/_provision/{prefix}/_matrix/provision/v3/{path}?user_id={encoded_uid}"
    ))
}

fn non_empty(value: Option<String>) -> Option<String> {
    value.and_then(|s| {
        let trimmed = s.trim();
        if trimmed.is_empty() {
            None
        } else {
            Some(trimmed.to_owned())
        }
    })
}

fn format_http_error(status: StatusCode, body: &str, network: Network) -> String {
    let label = default_network_label(network);
    if let Ok(parsed) = serde_json::from_str::<RawError>(body) {
        if let Some(msg) = non_empty(parsed.error) {
            return msg;
        }
        if let Some(code) = non_empty(parsed.errcode) {
            return format!("{label} bridge error ({code}).");
        }
    }
    match status {
        StatusCode::NOT_FOUND => {
            format!("{label} bridge provisioning route was not found on this server.")
        }
        StatusCode::UNAUTHORIZED | StatusCode::FORBIDDEN => {
            format!("Not authorized to manage {label} bridge logins.")
        }
        StatusCode::BAD_GATEWAY | StatusCode::SERVICE_UNAVAILABLE | StatusCode::GATEWAY_TIMEOUT => {
            format!("{label} bridge is unreachable right now.")
        }
        _ => format!("{label} bridge returned HTTP {}.", status.as_u16()),
    }
}

async fn send_json<T: for<'de> Deserialize<'de>>(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
    method: Method,
    path: &str,
    body: Option<Value>,
    timeout: Duration,
) -> Result<T, String> {
    let url = build_url(auth, network, path)?;
    let mut req = http
        .request(method, url)
        .bearer_auth(&auth.access_token)
        .timeout(timeout);
    if let Some(payload) = body {
        req = req.json(&payload);
    }
    let resp = req
        .send()
        .await
        .map_err(|e| format!("Could not reach {} bridge: {e}", default_network_label(network)))?;
    let status = resp.status();
    let text = resp.text().await.map_err(|e| e.to_string())?;
    if !status.is_success() {
        return Err(format_http_error(status, &text, network));
    }
    if text.trim().is_empty() {
        serde_json::from_str("{}").map_err(|e| e.to_string())
    } else {
        serde_json::from_str(&text).map_err(|e| format!("Invalid bridge response: {e}"))
    }
}

fn map_flow(raw: RawFlow) -> ProvisionFlow {
    ProvisionFlow {
        name: if raw.name.trim().is_empty() {
            raw.id.clone()
        } else {
            raw.name
        },
        id: raw.id,
        description: raw.description,
    }
}

fn map_login(raw: RawLogin) -> ProvisionLogin {
    let state_event = non_empty(raw.state_event)
        .or_else(|| raw.state.as_ref().and_then(|s| non_empty(s.state_event.clone())))
        .unwrap_or_else(|| "UNKNOWN".to_owned());
    let state_ts = raw.state_ts.or_else(|| raw.state.as_ref().and_then(|s| s.timestamp));
    let state_message = raw.state.as_ref().and_then(|s| {
        non_empty(s.message.clone())
            .or_else(|| non_empty(s.reason.clone()))
            .or_else(|| non_empty(s.error.clone()))
    });
    let (phone, username, display_name, avatar_url) = match raw.profile {
        Some(p) => (
            non_empty(p.phone),
            non_empty(p.username),
            non_empty(p.name),
            non_empty(p.avatar),
        ),
        None => (None, None, None, None),
    };
    let name = if raw.name.trim().is_empty() {
        display_name
            .clone()
            .or_else(|| phone.clone())
            .or_else(|| username.clone())
            .unwrap_or_else(|| raw.id.clone())
    } else {
        raw.name
    };
    ProvisionLogin {
        id: raw.id,
        name,
        state: state_event,
        state_ts,
        state_message,
        phone,
        username,
        display_name,
        avatar_url,
    }
}

fn map_step(network: Network, fallback_process_id: &str, raw: RawStep) -> ProvisionStep {
    let process_id = non_empty(raw.login_id).unwrap_or_else(|| fallback_process_id.to_owned());
    let display_and_wait = raw.display_and_wait.map(|d| ProvisionDisplayWait {
        wait_type: d.wait_type,
        data: d.data,
        image_url: non_empty(d.image_url),
    });
    let fields = raw.user_input.map(|ui| {
        ui.fields
            .into_iter()
            .map(|f| ProvisionInputField {
                name: if f.name.trim().is_empty() {
                    f.id.clone()
                } else {
                    f.name
                },
                id: f.id,
                field_type: f.field_type,
                description: non_empty(f.description),
                pattern: non_empty(f.pattern),
                default_value: non_empty(f.default_value),
                options: f.options.filter(|o| !o.is_empty()),
            })
            .collect()
    });
    let completed_login_id = raw.complete.and_then(|c| non_empty(c.user_login_id));
    ProvisionStep {
        network,
        process_id,
        step_id: raw.step_id,
        step_type: raw.step_type,
        instructions: non_empty(raw.instructions),
        display_and_wait,
        fields,
        completed_login_id,
    }
}

pub async fn whoami(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
) -> Result<ProvisionWhoami, String> {
    let raw: RawWhoami = send_json(http, auth, network, Method::GET, "whoami", None, SHORT_TIMEOUT).await?;
    let display_name = raw
        .network
        .and_then(|n| non_empty(Some(n.displayname)))
        .unwrap_or_else(|| default_network_label(network).to_owned());
    Ok(ProvisionWhoami {
        network,
        display_name,
        bridge_bot: non_empty(raw.bridge_bot),
        flows: raw.login_flows.into_iter().map(map_flow).collect(),
        logins: raw.logins.into_iter().map(map_login).collect(),
    })
}

pub async fn flows(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
) -> Result<Vec<ProvisionFlow>, String> {
    let raw: RawFlowsResp = send_json(
        http,
        auth,
        network,
        Method::GET,
        "login/flows",
        None,
        SHORT_TIMEOUT,
    )
    .await?;
    Ok(raw.flows.into_iter().map(map_flow).collect())
}

pub async fn logins(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
) -> Result<Vec<ProvisionLogin>, String> {
    Ok(whoami(http, auth, network).await?.logins)
}

pub async fn start_login(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
    flow_id: &str,
) -> Result<ProvisionStep, String> {
    let path = format!("login/start/{}", encode_part(flow_id));
    let raw: RawStep = send_json(
        http,
        auth,
        network,
        Method::POST,
        &path,
        Some(json!({})),
        SHORT_TIMEOUT,
    )
    .await?;
    Ok(map_step(network, "", raw))
}

pub async fn submit_step(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
    process_id: &str,
    step_id: &str,
    step_type: &str,
    input: Option<HashMap<String, String>>,
) -> Result<ProvisionStep, String> {
    let path = format!(
        "login/step/{}/{}/{}",
        encode_part(process_id),
        encode_part(step_id),
        encode_part(step_type)
    );
    let body = match input {
        Some(map) => serde_json::to_value(map).map_err(|e| e.to_string())?,
        None => json!({}),
    };
    let timeout = if step_type == "display_and_wait" {
        WAIT_TIMEOUT
    } else {
        SHORT_TIMEOUT
    };
    let raw: RawStep =
        send_json(http, auth, network, Method::POST, &path, Some(body), timeout).await?;
    Ok(map_step(network, process_id, raw))
}

pub async fn cancel_login(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
    process_id: &str,
) -> Result<(), String> {
    let path = format!("login/cancel/{}", encode_part(process_id));
    let _: Value = send_json(
        http,
        auth,
        network,
        Method::POST,
        &path,
        Some(json!({})),
        SHORT_TIMEOUT,
    )
    .await?;
    Ok(())
}

pub async fn logout_login(
    http: &Client,
    auth: &ProvisionAuth,
    network: Network,
    login_id: &str,
) -> Result<(), String> {
    let path = format!("logout/{}", encode_part(login_id));
    let _: Value = send_json(
        http,
        auth,
        network,
        Method::POST,
        &path,
        Some(json!({})),
        SHORT_TIMEOUT,
    )
    .await?;
    Ok(())
}
