use anyhow::{Context, Result};
use chrono::Utc;
use proto_gen::{
    federated_service_client::FederatedServiceClient, GetAggregatedUpdateRequest, ModelUpdate,
    SubmitUpdateRequest,
};
use std::path::PathBuf;
use tokio::sync::mpsc;
use tonic::transport::Channel;
use tracing::{debug, info};
use uuid::Uuid;

/// Receives gradient deltas from skill-executor hooks and uploads them to the orchestrator.
/// Applies aggregated models received back from the orchestrator.
pub struct FederatedClient {
    robot_id: String,
    grpc: FederatedServiceClient<Channel>,
    skill_cache_dir: PathBuf,
}

impl FederatedClient {
    pub fn new(
        robot_id: impl Into<String>,
        grpc: FederatedServiceClient<Channel>,
        skill_cache_dir: PathBuf,
    ) -> Self {
        Self {
            robot_id: robot_id.into(),
            grpc,
            skill_cache_dir,
        }
    }

    /// Submit a gradient delta to the orchestrator's FedAvg aggregation pool.
    pub async fn submit_update(
        &mut self,
        skill_id: &str,
        base_version: &str,
        gradient_delta: Vec<u8>,
        num_training_samples: i32,
        local_loss: f32,
    ) -> Result<String> {
        let update = ModelUpdate {
            update_id: Uuid::new_v4().to_string(),
            skill_id: skill_id.to_string(),
            robot_id: self.robot_id.clone(),
            base_version: base_version.to_string(),
            gradient_delta,
            num_training_samples,
            local_loss,
            timestamp_ms: Utc::now().timestamp_millis(),
        };

        let response = self
            .grpc
            .submit_update(SubmitUpdateRequest {
                update: Some(update),
            })
            .await
            .context("submitting model update")?
            .into_inner();

        info!(
            skill_id,
            round = response.aggregation_round_id,
            "model update submitted"
        );

        Ok(response.aggregation_round_id)
    }

    /// Apply a P2P gradient delta received from a peer robot to the local skill cache.
    pub async fn apply_p2p_update(
        &self,
        skill_id: &str,
        robot_id: &str,
        update_id: &str,
        gradient_delta_b64: &str,
    ) -> Result<()> {
        use base64::Engine as _;
        let delta = base64::engine::general_purpose::STANDARD
            .decode(gradient_delta_b64)
            .context("decoding P2P gradient delta")?;
        let path = self.skill_cache_dir.join(
            format!("{}_p2p_{}.delta", skill_id, update_id)
        );
        tokio::fs::write(&path, &delta)
            .await
            .context("writing P2P delta to cache")?;
        info!(
            skill_id,
            from = robot_id,
            bytes = delta.len(),
            "P2P model delta applied to skill cache"
        );
        Ok(())
    }

    /// Stream aggregated model updates from the orchestrator and apply them
    /// to the local skill cache.
    pub async fn watch_aggregated_updates(
        &mut self,
        skill_id: &str,
        current_version: &str,
        apply_tx: mpsc::Sender<(String, Vec<u8>)>, // (new_version, delta_bytes)
    ) -> Result<()> {
        let mut stream = self
            .grpc
            .stream_aggregated_updates(GetAggregatedUpdateRequest {
                skill_id: skill_id.to_string(),
                current_version: current_version.to_string(),
            })
            .await
            .context("opening aggregated update stream")?
            .into_inner();

        while let Some(update) = stream.message().await? {
            debug!(
                skill_id = %update.skill_id,
                new_version = %update.new_version,
                contributors = update.num_contributors,
                "aggregated model update received"
            );

            // Persist the aggregated delta to the skill cache directory
            let delta_path = self
                .skill_cache_dir
                .join(format!("{}_{}.delta", update.skill_id, update.new_version));
            tokio::fs::write(&delta_path, &update.aggregated_delta)
                .await
                .context("writing aggregated delta")?;

            apply_tx
                .send((update.new_version, update.aggregated_delta))
                .await
                .ok();
        }

        Ok(())
    }
}
