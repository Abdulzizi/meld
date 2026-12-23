#[tauri::command]
pub async fn engine_accounts() -> Result<Vec<crate::local::mapper::EngineAccount>, String> {
    let data = crate::engine::query_async(serde_json::json!({ "q": "accounts" })).await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid accounts payload: {e}"))
}

fn validate_engine_command(command: &serde_json::Value) -> Result<(), String> {
    let cmd = command.get("cmd").and_then(|v| v.as_str());
    match cmd {
        Some(
            "wa_login"
            | "wa_logout"
            | "tg_login"
            | "tg_qr_login"
            | "tg_code"
            | "tg_password"
            | "tg_logout"
            | "status",
        ) => Ok(()),
        _ => Err("command not allowed".to_owned()),
    }
}

#[tauri::command]
pub async fn engine_command(command: serde_json::Value) -> Result<(), String> {
    validate_engine_command(&command)?;
    crate::engine::command_async(command).await
}

#[tauri::command]
pub async fn set_wa_account_label(account: String, label: String) -> Result<(), String> {
    crate::engine::command_async(serde_json::json!({
        "cmd": "set_wa_label",
        "account": account,
        "label": label,
    }))
    .await
}

#[cfg(test)]
mod tests {
    use super::validate_engine_command;
    use serde_json::json;

    #[test]
    fn allows_only_auth_and_status_commands() {
        for cmd in [
            "wa_login",
            "wa_logout",
            "tg_login",
            "tg_qr_login",
            "tg_code",
            "tg_password",
            "tg_logout",
            "status",
        ] {
            assert!(
                validate_engine_command(&json!({ "cmd": cmd })).is_ok(),
                "expected {cmd} to be allowed"
            );
        }
        for cmd in ["send_media", "send", "delete", "clear_media_cache", ""] {
            assert_eq!(
                validate_engine_command(&json!({ "cmd": cmd })),
                Err("command not allowed".to_owned())
            );
        }
        assert_eq!(
            validate_engine_command(&json!({})),
            Err("command not allowed".to_owned())
        );
    }
}
