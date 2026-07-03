mod config;

use anyhow::{Context, Result};
use libp2p::identity::Keypair;
use proto_gen::{
    federated_service_client::FederatedServiceClient,
    robot_service_client::RobotServiceClient,
    skill_service_client::SkillServiceClient,
    DeployAck, HeartbeatRequest, RegisterRequest, SkillExecutionResult,
};
use ros2_bridge::{adapter::RobotAdapter, bridge::Ros2Bridge, differential_drive::DifferentialDriveAdapter};
use skill_executor::{manifest::SkillManifest, SkillExecutor};
use fed_client::FederatedClient;
use p2p::SwarmGossipClient;
use std::collections::HashMap;
use std::sync::Arc;
use tokio::sync::RwLock;
use tokio::time::{interval, Duration};
use tokio_stream::{wrappers::IntervalStream, StreamExt};
use tonic::transport::Channel;
use tracing::{error, info, warn};

#[tokio::main]
async fn main() -> Result<()> {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::from_default_env()
                .add_directive("agent=info".parse()?)
                .add_directive("ros2_bridge=info".parse()?)
                .add_directive("skill_executor=info".parse()?)
                .add_directive("p2p=info".parse()?),
        )
        .init();

    let cfg = config::load()?;
    info!(orchestrator_addr = %cfg.orchestrator_addr, "SwarmOS agent starting");

    tokio::fs::create_dir_all(&cfg.skill_cache_dir).await?;

    // --- ROS2 / adapter setup ---
    let _bridge = Ros2Bridge::new("swarm_agent", &cfg.ros2_namespace)?;

    #[cfg(feature = "ros2")]
    let adapter: Arc<dyn RobotAdapter> = {
        let a = Arc::new(DifferentialDriveAdapter::new(_bridge.node.clone(), &cfg.ros2_namespace)?);
        a.start_subscribers().await?;
        Ros2Bridge::spin(_bridge.node.clone());
        a
    };

    #[cfg(not(feature = "ros2"))]
    let adapter: Arc<dyn RobotAdapter> = {
        let a = Arc::new(DifferentialDriveAdapter::new(&cfg.ros2_namespace)?);
        a.start_subscribers().await?;
        a
    };

    // --- gRPC channel ---
    let channel = Channel::from_shared(cfg.orchestrator_addr.clone())?.connect_lazy();
    let mut robot_client = RobotServiceClient::new(channel.clone());
    let skill_client = SkillServiceClient::new(channel.clone());
    let fed_grpc = FederatedServiceClient::new(channel.clone());

    // --- Register ---
    let mut caps = adapter.capabilities();
    caps.robot_id = cfg.robot_id.clone().unwrap_or_default();
    let reg_response = robot_client
        .register(RegisterRequest {
            capabilities: Some(caps),
            agent_version: env!("CARGO_PKG_VERSION").to_string(),
            orchestrator_addr: cfg.orchestrator_addr.clone(),
        })
        .await
        .context("registering with orchestrator")?
        .into_inner();

    let robot_id = if !reg_response.assigned_robot_id.is_empty() {
        reg_response.assigned_robot_id.clone()
    } else {
        cfg.robot_id.clone().unwrap_or_else(|| uuid::Uuid::new_v4().to_string())
    };
    info!(%robot_id, "registered with orchestrator");

    // --- Federated learning client ---
    let fed_client = FederatedClient::new(
        &robot_id,
        fed_grpc,
        std::path::PathBuf::from(&cfg.skill_cache_dir),
    );

    // --- P2P gossip ---
    let keypair = Keypair::generate_ed25519();
    let listen_addr: libp2p::Multiaddr = cfg.p2p_listen_addr.parse()?;
    let mut bootstrap: Vec<libp2p::Multiaddr> = cfg
        .p2p_bootstrap_peers
        .iter()
        .filter_map(|s| s.parse().ok())
        .collect();
    if !reg_response.p2p_bootstrap_addr.is_empty() {
        if let Ok(addr) = reg_response.p2p_bootstrap_addr.parse() {
            bootstrap.push(addr);
        }
    }
    let (_gossip_client, mut p2p_rx) =
        SwarmGossipClient::start(keypair, listen_addr, bootstrap).await?;

    // --- Skill state ---
    let current_skill_id: Arc<RwLock<Option<String>>> = Arc::new(RwLock::new(None));
    let current_executor: Arc<RwLock<Option<Arc<SkillExecutor>>>> = Arc::new(RwLock::new(None));

    // --- Main loop ---
    let heartbeat_tick = interval(Duration::from_millis(cfg.heartbeat_interval_ms));
    let mut heartbeat_stream = IntervalStream::new(heartbeat_tick);
    let shutdown = tokio::signal::ctrl_c();
    tokio::pin!(shutdown);

    info!("agent loop running");

    loop {
        tokio::select! {
            _ = heartbeat_stream.next() => {
                let skill_guard = current_skill_id.read().await;
                match adapter.robot_state(&robot_id, skill_guard.as_deref()).await {
                    Ok(state) => {
                        match robot_client.heartbeat(HeartbeatRequest { state: Some(state) }).await {
                            Ok(resp) => {
                                let resp = resp.into_inner();
                                if let Some(cmd) = resp.command {
                                    drop(skill_guard);
                                    handle_orchestrator_command(
                                        cmd, &robot_id, &cfg.orchestrator_http_addr,
                                        &cfg.skill_cache_dir,
                                        &skill_client, &current_skill_id,
                                        &current_executor, adapter.clone(),
                                    ).await;
                                }
                            }
                            Err(e) => warn!(error = %e, "heartbeat failed"),
                        }
                    }
                    Err(e) => warn!(error = %e, "failed to poll robot state"),
                }
            }

            Some(update) = p2p_rx.recv() => {
                info!(skill_id = %update.skill_id, from = %update.robot_id, "P2P model update received");
                if let Err(e) = fed_client.apply_p2p_update(
                    &update.skill_id,
                    &update.robot_id,
                    &update.update_id,
                    &update.gradient_delta_b64,
                ).await {
                    warn!(error = %e, "P2P model update apply failed");
                }
            }

            _ = &mut shutdown => {
                info!("shutting down agent");
                if let Some(exec) = current_executor.read().await.as_ref() {
                    exec.stop();
                }
                break;
            }
        }
    }

    Ok(())
}

/// Fetch deploy-time params from the orchestrator REST API.
/// Returns an empty map if unavailable (graceful degradation).
async fn fetch_deploy_params(
    http_base: &str,
    robot_id: &str,
) -> HashMap<String, String> {
    let url = format!("{}/api/v1/robots/{}/pending-deploy", http_base, robot_id);
    match reqwest::get(&url).await {
        Ok(resp) => {
            if let Ok(body) = resp.json::<serde_json::Value>().await {
                if let Some(params_val) = body.get("params") {
                    if let Ok(params) = serde_json::from_value::<HashMap<String, String>>(params_val.clone()) {
                        return params;
                    }
                }
            }
            HashMap::new()
        }
        Err(e) => {
            warn!(error = %e, "could not fetch deploy params — proceeding with empty params");
            HashMap::new()
        }
    }
}

async fn handle_orchestrator_command(
    cmd: proto_gen::heartbeat_response::Command,
    robot_id: &str,
    orchestrator_http_addr: &str,
    skill_cache_dir: &str,
    skill_client: &SkillServiceClient<Channel>,
    current_skill_id: &Arc<RwLock<Option<String>>>,
    current_executor: &Arc<RwLock<Option<Arc<SkillExecutor>>>>,
    adapter: Arc<dyn RobotAdapter>,
) {
    use proto_gen::heartbeat_response::Command;
    match cmd {
        Command::DeploySkillId(skill_id) => {
            info!(%skill_id, "orchestrator requested skill deploy");
            let params = fetch_deploy_params(orchestrator_http_addr, robot_id).await;
            match deploy_skill(&skill_id, robot_id, skill_cache_dir, skill_client, current_executor, adapter, params).await {
                Ok(()) => *current_skill_id.write().await = Some(skill_id),
                Err(e) => error!(error = %e, "skill deploy failed"),
            }
        }
        Command::CancelSkillId(skill_id) => {
            info!(%skill_id, "orchestrator requested skill cancel");
            if let Some(exec) = current_executor.read().await.as_ref() {
                exec.stop();
            }
            *current_skill_id.write().await = None;
        }
    }
}

async fn deploy_skill(
    skill_id: &str,
    robot_id: &str,
    skill_cache_dir: &str,
    skill_client: &SkillServiceClient<Channel>,
    current_executor: &Arc<RwLock<Option<Arc<SkillExecutor>>>>,
    adapter: Arc<dyn RobotAdapter>,
    params: HashMap<String, String>,
) -> Result<()> {
    // Stop current skill
    if let Some(exec) = current_executor.read().await.as_ref() {
        exec.stop();
    }

    // Stream ONNX from orchestrator
    let mut stream = skill_client
        .clone()
        .deploy_skill(proto_gen::DeployRequest {
            skill_id: skill_id.to_string(),
            robot_id: robot_id.to_string(),
            manifest: None,
        })
        .await?
        .into_inner();

    let onnx_path = std::path::PathBuf::from(skill_cache_dir).join(format!("{}.onnx", skill_id));
    let manifest_path = std::path::PathBuf::from(skill_cache_dir).join(format!("{}.yaml", skill_id));

    // Stream ONNX chunks to a temp file then atomically rename (BUG-4)
    let tmp_path = std::path::PathBuf::from(skill_cache_dir).join(format!("{}.onnx.tmp", skill_id));
    {
        use tokio::io::AsyncWriteExt;
        let mut tmp_file = tokio::fs::File::create(&tmp_path).await?;
        let mut total_bytes = 0usize;
        while let Some(chunk) = stream.message().await? {
            tmp_file.write_all(&chunk.data).await?;
            total_bytes += chunk.data.len();
        }
        tmp_file.flush().await?;
        info!(%skill_id, bytes = total_bytes, "ONNX model downloaded");
    }
    tokio::fs::rename(&tmp_path, &onnx_path).await?;

    // Acknowledge successful deployment to orchestrator (BUG-2)
    skill_client.clone()
        .acknowledge_deploy(DeployAck {
            skill_id: skill_id.to_string(),
            success: true,
            error_message: String::new(),
        })
        .await
        .ok();

    let manifest = SkillManifest::from_file(&manifest_path).unwrap_or_else(|_| SkillManifest {
        name: skill_id.to_string(),
        version: "unknown".into(),
        description: String::new(),
        input_schema: vec![],
        output_schema: vec![],
        hardware_requirements: skill_executor::manifest::HardwareRequirements {
            min_dof: 0, sensors: vec![], requires_flight: false, min_battery_percent: 0.0,
        },
        author: String::new(),
    });

    let executor = Arc::new(SkillExecutor::new_with_params(onnx_path, manifest, params)?);
    let exec_clone = executor.clone();
    let skill_client_clone = skill_client.clone();
    let skill_id_clone = skill_id.to_string();
    let robot_id_clone = robot_id.to_string();
    tokio::spawn(async move {
        let start = std::time::Instant::now();
        let result = exec_clone.run(adapter).await;
        if let Err(ref e) = result {
            error!(error = %e, "skill executor error");
        }
        // Report execution result to orchestrator (BUG-2)
        let duration_seconds = start.elapsed().as_secs_f32();
        let success = result.is_ok();
        skill_client_clone
            .report_execution(SkillExecutionResult {
                skill_id: skill_id_clone,
                robot_id: robot_id_clone,
                success,
                duration_seconds,
                timestamp_ms: chrono::Utc::now().timestamp_millis(),
            })
            .await
            .ok();
    });
    *current_executor.write().await = Some(executor);
    Ok(())
}
