use serde::Deserialize;

#[derive(Debug, Deserialize)]
pub struct AgentConfig {
    pub robot_id: Option<String>, // assigned by orchestrator if not set
    pub orchestrator_addr: String,
    /// HTTP base URL for the orchestrator REST API (e.g. "http://localhost:8080").
    /// Used to fetch deploy-time skill parameters without proto changes.
    pub orchestrator_http_addr: String,
    pub grpc_tls: bool,
    pub heartbeat_interval_ms: u64,
    pub skill_cache_dir: String,
    pub p2p_listen_addr: String,
    pub p2p_bootstrap_peers: Vec<String>,
    pub ros2_namespace: String,
    pub chassis_type: String,
    pub simulated: bool,
}

impl Default for AgentConfig {
    fn default() -> Self {
        Self {
            robot_id: None,
            orchestrator_addr: "http://localhost:9090".into(),
            orchestrator_http_addr: "http://localhost:8080".into(),
            grpc_tls: false,
            heartbeat_interval_ms: 500,
            skill_cache_dir: "/tmp/swarm-skills".into(),
            p2p_listen_addr: "/ip4/0.0.0.0/tcp/0".into(),
            p2p_bootstrap_peers: vec![],
            ros2_namespace: "robot".into(),
            chassis_type: "generic_differential_drive".into(),
            simulated: false,
        }
    }
}

pub fn load() -> anyhow::Result<AgentConfig> {
    let cfg = config::Config::builder()
        .add_source(config::File::with_name("swarm-agent").required(false))
        .add_source(config::Environment::with_prefix("SWARM_AGENT"))
        .build()?;
    Ok(cfg.try_deserialize().unwrap_or_default())
}
