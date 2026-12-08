pub mod bridge;
pub mod media;
pub mod session;
pub mod sync;
pub mod timeline;
pub mod voice;

use std::{
    collections::{HashMap, HashSet},
    path::PathBuf,
    sync::Arc,
    time::Duration,
};

use matrix_sdk::Client;
use matrix_sdk_ui::sync_service::SyncService;
use tauri::AppHandle;
use tokio::{
    sync::{Mutex, RwLock},
    task::JoinHandle,
};

use crate::dto::{Network, Session};

use self::{
    bridge::load_bridge_cache,
    session::bridge_cache_path,
    sync::{spawn_bridge_probe_worker, spawn_room_list_watcher, spawn_sync_state_watcher},
    timeline::{ActiveThreadTimeline, ActiveTimeline},
};

pub struct ActiveSession {
    pub session: Session,
    pub client: Client,
    pub sync_service: SyncService,
    pub bridge_cache: Arc<RwLock<HashMap<String, Network>>>,
    pub active_timeline: Arc<Mutex<Option<ActiveTimeline>>>,
    pub active_thread: Arc<Mutex<Option<ActiveThreadTimeline>>>,
    pub provision_waiters: Arc<Mutex<HashMap<String, JoinHandle<()>>>>,
    pub tasks: Vec<JoinHandle<()>>,
}

impl ActiveSession {
    pub async fn shutdown(self) -> Client {
        if let Some(thread) = self.active_thread.lock().await.take() {
            thread.abort();
        }
        if let Some(tl) = self.active_timeline.lock().await.take() {
            tl.abort();
        }
        let mut waiters = self.provision_waiters.lock().await;
        for (_, handle) in waiters.drain() {
            handle.abort();
        }
        drop(waiters);
        self.sync_service.stop().await;
        for handle in self.tasks {
            handle.abort();
        }
        self.client
    }
}

pub struct AppState {
    pub data_dir: PathBuf,
    pub http: reqwest::Client,
    pub active: Mutex<Option<ActiveSession>>,
}

impl AppState {
    pub fn new(data_dir: PathBuf) -> Self {
        let http = reqwest::Client::builder()
            .connect_timeout(Duration::from_secs(15))
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        Self {
            data_dir,
            http,
            active: Mutex::new(None),
        }
    }
}

pub async fn start_active_session(
    app: AppHandle,
    data_dir: &std::path::Path,
    client: Client,
    session: Session,
) -> Result<ActiveSession, String> {
    let sync_service = SyncService::builder(client.clone())
        .with_offline_mode()
        .build()
        .await
        .map_err(|e| e.to_string())?;

    sync_service.start().await;

    let cache_path = bridge_cache_path(data_dir);
    let bridge_cache = Arc::new(RwLock::new(load_bridge_cache(&cache_path)));
    let probing = Arc::new(Mutex::new(HashSet::new()));

    let sync_state_task = spawn_sync_state_watcher(app.clone(), client.clone(), &sync_service);
    let (probe_tx, probe_task) = spawn_bridge_probe_worker(
        app.clone(),
        client.clone(),
        bridge_cache.clone(),
        probing.clone(),
        cache_path,
    );
    let room_list_task = spawn_room_list_watcher(
        app,
        client.clone(),
        &sync_service,
        bridge_cache.clone(),
        probing,
        probe_tx,
    )
    .await?;

    Ok(ActiveSession {
        session,
        client,
        sync_service,
        bridge_cache,
        active_timeline: Arc::new(Mutex::new(None)),
        active_thread: Arc::new(Mutex::new(None)),
        provision_waiters: Arc::new(Mutex::new(HashMap::new())),
        tasks: vec![sync_state_task, room_list_task, probe_task],
    })
}
