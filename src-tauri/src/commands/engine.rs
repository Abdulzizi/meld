#[tauri::command]
pub async fn engine_command(command: serde_json::Value) -> Result<(), String> {
    tokio::task::spawn_blocking(move || crate::engine::command(command))
        .await
        .map_err(|e| e.to_string())?
}
