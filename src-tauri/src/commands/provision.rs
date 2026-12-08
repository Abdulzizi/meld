use std::{collections::HashMap, sync::Arc};

use tauri::{AppHandle, Emitter, State};
use tokio::{
    sync::{oneshot, Mutex},
    task::JoinHandle,
};

use crate::{
    core::AppState,
    dto::{
        Network, ProvisionFlow, ProvisionLogin, ProvisionStep, ProvisionStepEvent, ProvisionWhoami,
    },
    provision::{self, network_prefix, ProvisionAuth},
};

type WaiterMap = Arc<Mutex<HashMap<String, JoinHandle<()>>>>;

async fn provision_context(
    state: &State<'_, AppState>,
) -> Result<(reqwest::Client, ProvisionAuth, WaiterMap), String> {
    let guard = state.active.lock().await;
    let active = guard
        .as_ref()
        .ok_or_else(|| "no active session".to_owned())?;
    let access_token = active
        .client
        .access_token()
        .ok_or_else(|| "missing Matrix access token".to_owned())?;
    let auth = ProvisionAuth {
        homeserver_url: active.session.homeserver_url.clone(),
        user_id: active.session.user_id.clone(),
        access_token,
    };
    Ok((state.http.clone(), auth, active.provision_waiters.clone()))
}

fn waiter_key(network: Network, process_id: &str) -> Result<String, String> {
    Ok(format!("{}:{process_id}", network_prefix(network)?))
}

#[tauri::command]
pub async fn provision_whoami(
    state: State<'_, AppState>,
    network: Network,
) -> Result<ProvisionWhoami, String> {
    let (http, auth, _) = provision_context(&state).await?;
    provision::whoami(&http, &auth, network).await
}

#[tauri::command]
pub async fn provision_flows(
    state: State<'_, AppState>,
    network: Network,
) -> Result<Vec<ProvisionFlow>, String> {
    let (http, auth, _) = provision_context(&state).await?;
    provision::flows(&http, &auth, network).await
}

#[tauri::command]
pub async fn provision_logins(
    state: State<'_, AppState>,
    network: Network,
) -> Result<Vec<ProvisionLogin>, String> {
    let (http, auth, _) = provision_context(&state).await?;
    provision::logins(&http, &auth, network).await
}

#[tauri::command]
pub async fn provision_start(
    app: AppHandle,
    state: State<'_, AppState>,
    network: Network,
    flow: String,
) -> Result<ProvisionStep, String> {
    let (http, auth, _) = provision_context(&state).await?;
    let step = provision::start_login(&http, &auth, network, &flow).await?;
    let _ = app.emit(
        "provision_step",
        ProvisionStepEvent {
            network,
            process_id: step.process_id.clone(),
            step: Some(step.clone()),
            error: None,
        },
    );
    Ok(step)
}

#[tauri::command]
pub async fn provision_step(
    app: AppHandle,
    state: State<'_, AppState>,
    network: Network,
    process_id: String,
    step_id: String,
    step_type: String,
    input: Option<HashMap<String, String>>,
) -> Result<ProvisionStep, String> {
    let (http, auth, waiters) = provision_context(&state).await?;
    if step_type != "display_and_wait" {
        let result =
            provision::submit_step(&http, &auth, network, &process_id, &step_id, &step_type, input)
                .await;
        match &result {
            Ok(step) => {
                let _ = app.emit(
                    "provision_step",
                    ProvisionStepEvent {
                        network,
                        process_id: step.process_id.clone(),
                        step: Some(step.clone()),
                        error: None,
                    },
                );
            }
            Err(err) => {
                let _ = app.emit(
                    "provision_step",
                    ProvisionStepEvent {
                        network,
                        process_id: process_id.clone(),
                        step: None,
                        error: Some(err.clone()),
                    },
                );
            }
        }
        return result;
    }

    let key = waiter_key(network, &process_id)?;
    let (tx, rx) = oneshot::channel::<Result<ProvisionStep, String>>();
    let key_clone = key.clone();
    let waiters_clone = waiters.clone();
    let process_clone = process_id.clone();
    let app_clone = app.clone();

    let handle = tokio::spawn(async move {
        let res = provision::submit_step(
            &http,
            &auth,
            network,
            &process_clone,
            &step_id,
            &step_type,
            input,
        )
        .await;
        waiters_clone.lock().await.remove(&key_clone);
        match &res {
            Ok(step) => {
                let _ = app_clone.emit(
                    "provision_step",
                    ProvisionStepEvent {
                        network,
                        process_id: step.process_id.clone(),
                        step: Some(step.clone()),
                        error: None,
                    },
                );
            }
            Err(err) => {
                let _ = app_clone.emit(
                    "provision_step",
                    ProvisionStepEvent {
                        network,
                        process_id: process_clone,
                        step: None,
                        error: Some(err.clone()),
                    },
                );
            }
        }
        let _ = tx.send(res);
    });

    if let Some(prev) = waiters.lock().await.insert(key, handle) {
        prev.abort();
    }

    match rx.await {
        Ok(res) => res,
        Err(_) => Err("cancelled".to_owned()),
    }
}

#[tauri::command]
pub async fn provision_cancel(
    state: State<'_, AppState>,
    network: Network,
    process_id: String,
) -> Result<(), String> {
    let (http, auth, waiters) = provision_context(&state).await?;
    let key = waiter_key(network, &process_id)?;
    if let Some(handle) = waiters.lock().await.remove(&key) {
        handle.abort();
    }
    let _ = provision::cancel_login(&http, &auth, network, &process_id).await;
    Ok(())
}

#[tauri::command]
pub async fn provision_logout(
    state: State<'_, AppState>,
    network: Network,
    login_id: String,
) -> Result<(), String> {
    let (http, auth, _) = provision_context(&state).await?;
    provision::logout_login(&http, &auth, network, &login_id).await
}
