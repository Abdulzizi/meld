#[tauri::command]
pub async fn engine_accounts() -> Result<Vec<crate::local::mapper::EngineAccount>, String> {
    let data = crate::engine::query_async(serde_json::json!({ "q": "accounts" })).await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid accounts payload: {e}"))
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
