use serde::{Deserialize, Serialize};

/// Wire format for skill model updates exchanged over P2P GossipSub.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ModelUpdateMessage {
    pub update_id: String,
    pub skill_id: String,
    pub robot_id: String,
    pub base_version: String,
    /// Base64-encoded gradient delta bytes
    pub gradient_delta_b64: String,
    pub num_training_samples: u32,
    pub local_loss: f32,
    pub timestamp_ms: i64,
}
