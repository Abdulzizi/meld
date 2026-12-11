#[tauri::command]
pub async fn engine_command(command: serde_json::Value) -> Result<(), String> {
    tokio::task::spawn_blocking(move || crate::engine::command(command))
        .await
        .map_err(|e| e.to_string())?
}

#[tauri::command]
pub async fn engine_accounts() -> Result<Vec<crate::local::mapper::EngineAccount>, String> {
    let data = crate::engine::query_async(serde_json::json!({ "q": "accounts" })).await?;
    if data.is_null() {
        return Ok(Vec::new());
    }
    serde_json::from_value(data).map_err(|e| format!("invalid accounts payload: {e}"))
}
