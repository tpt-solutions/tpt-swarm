use anyhow::{bail, Context, Result};
use ndarray::Array2;
use ort::{
    inputs,
    session::{builder::GraphOptimizationLevel, Session},
    value::TensorRef,
};
use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use tokio::sync::watch;
use tracing::{debug, info, warn};

use ros2_bridge::adapter::{ActionCommand, RobotAdapter, SensorObservation};

use crate::manifest::SkillManifest;

pub struct SkillExecutor {
    manifest: SkillManifest,
    session: Mutex<Session>,
    stop_tx: watch::Sender<bool>,
}

impl SkillExecutor {
    pub fn new(model_path: PathBuf, manifest: SkillManifest) -> Result<Self> {
        let session = Session::builder()
            .map_err(|e| anyhow::anyhow!("creating ONNX session builder: {e}"))?
            .with_optimization_level(GraphOptimizationLevel::Level3)
            .map_err(|e| anyhow::anyhow!("setting optimization level: {e}"))?
            .commit_from_file(&model_path)
            .map_err(|e| anyhow::anyhow!("loading ONNX model {:?}: {e}", model_path))?;

        let (stop_tx, _) = watch::channel(false);

        info!(
            skill = manifest.name,
            version = manifest.version,
            "skill executor ready"
        );

        Ok(Self { manifest, session: Mutex::new(session), stop_tx })
    }

    pub async fn run(&self, adapter: Arc<dyn RobotAdapter>) -> Result<()> {
        let mut stop_rx = self.stop_tx.subscribe();
        let mut interval = tokio::time::interval(std::time::Duration::from_millis(50));

        info!(skill = self.manifest.name, "skill execution started");

        loop {
            tokio::select! {
                _ = interval.tick() => {
                    let obs = adapter.poll_state().await?;
                    match self.infer(&obs) {
                        Ok(cmd) => {
                            adapter.apply_action(cmd).await?;
                        }
                        Err(e) => {
                            warn!(error = %e, "inference error — skipping step");
                        }
                    }
                }
                _ = stop_rx.changed() => {
                    if *stop_rx.borrow() {
                        info!(skill = self.manifest.name, "skill execution stopped");
                        break;
                    }
                }
            }
        }

        adapter
            .apply_action(ActionCommand {
                linear: [0.0, 0.0, 0.0],
                angular: [0.0, 0.0, 0.0],
                joint_targets: vec![],
            })
            .await?;

        Ok(())
    }

    pub fn stop(&self) {
        let _ = self.stop_tx.send(true);
    }

    fn infer(&self, obs: &SensorObservation) -> Result<ActionCommand> {
        let tensor = obs.observation_tensor.clone();

        let cols = self
            .manifest
            .input_schema
            .first()
            .and_then(|s| s.shape.last().copied())
            .map(|d| d as usize)
            .unwrap_or(tensor.len());

        if tensor.len() < cols {
            bail!(
                "observation tensor too short: {} < {} expected",
                tensor.len(),
                cols
            );
        }

        let array = Array2::from_shape_vec((1, cols), tensor[..cols].to_vec())
            .context("building input array")?;

        let mut session = self.session.lock().expect("session mutex poisoned");

        let input_name = session
            .inputs()
            .first()
            .map(|i| i.name().to_owned())
            .unwrap_or_else(|| "input".to_owned());

        let outputs = session
            .run(inputs![input_name.as_str() => TensorRef::from_array_view(&array)?])
            .map_err(|e| anyhow::anyhow!("ONNX inference: {e}"))?;

        let output = &outputs[0];

        let (_, flat_slice) = output
            .try_extract_tensor::<f32>()
            .map_err(|e| anyhow::anyhow!("extracting output tensor: {e}"))?;
        let flat: Vec<f32> = flat_slice.to_vec();

        debug!(output = ?flat, "ONNX inference output");

        let linear_x = flat.first().copied().unwrap_or(0.0);
        let angular_z = flat.get(1).copied().unwrap_or(0.0);

        Ok(ActionCommand {
            linear: [linear_x, 0.0, 0.0],
            angular: [0.0, 0.0, angular_z],
            joint_targets: vec![],
        })
    }
}
