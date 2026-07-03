use anyhow::{bail, Context, Result};
use image::{imageops::FilterType, DynamicImage};
use ndarray::{Array2, Array4};
use ort::{
    inputs,
    session::{builder::GraphOptimizationLevel, Session},
    value::TensorRef,
};
use std::collections::HashMap;
use std::io::Cursor;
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
    params: HashMap<String, String>,
}

impl SkillExecutor {
    pub fn new(model_path: PathBuf, manifest: SkillManifest) -> Result<Self> {
        Self::new_with_params(model_path, manifest, HashMap::new())
    }

    pub fn new_with_params(
        model_path: PathBuf,
        manifest: SkillManifest,
        params: HashMap<String, String>,
    ) -> Result<Self> {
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
            params = ?params,
            "skill executor ready"
        );

        Ok(Self { manifest, session: Mutex::new(session), stop_tx, params })
    }

    /// Returns the value of a deploy-time parameter by name.
    pub fn get_param(&self, key: &str) -> Option<&str> {
        self.params.get(key).map(|s| s.as_str())
    }

    /// Returns a reference to all deploy-time parameters.
    pub fn params(&self) -> &HashMap<String, String> {
        &self.params
    }

    pub async fn run(&self, adapter: Arc<dyn RobotAdapter>) -> Result<()> {
        let mut stop_rx = self.stop_tx.subscribe();
        let mut interval = tokio::time::interval(std::time::Duration::from_millis(50));

        info!(skill = self.manifest.name, "skill execution started");

        loop {
            tokio::select! {
                _ = interval.tick() => {
                    let result = match self.manifest.input_type.as_str() {
                        "vision" => {
                            match adapter.capture_image().await {
                                Some(jpeg) => self.infer_vision(&jpeg),
                                None => {
                                    warn!(skill = self.manifest.name, "no image available for vision skill — skipping");
                                    continue;
                                }
                            }
                        }
                        _ => {
                            // "sensor" or "multimodal" — default sensor path
                            let obs = adapter.poll_state().await?;
                            self.infer(&obs)
                        }
                    };
                    match result {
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

    /// Run ONNX inference on a JPEG image (vision skills).
    /// Decodes the JPEG, resizes to the shape declared in the manifest input schema,
    /// normalises to [0.0, 1.0], and runs a CHW-layout ONNX forward pass.
    fn infer_vision(&self, jpeg_bytes: &[u8]) -> Result<ActionCommand> {
        let img = image::load(Cursor::new(jpeg_bytes), image::ImageFormat::Jpeg)
            .context("decoding JPEG from camera")?;

        // Determine target H×W from manifest input schema (default 224×224)
        let (target_h, target_w) = {
            let schema = self.manifest.input_schema.first();
            let h = schema.and_then(|s| s.shape.get(2).copied()).unwrap_or(224) as u32;
            let w = schema.and_then(|s| s.shape.get(3).copied()).unwrap_or(224) as u32;
            (h, w)
        };

        let resized = img.resize_exact(target_w, target_h, FilterType::Lanczos3);
        let rgb = resized.into_rgb8();

        // Build [1, 3, H, W] f32 tensor (CHW, normalised to [0, 1])
        let h = target_h as usize;
        let w = target_w as usize;
        let mut data = vec![0_f32; 3 * h * w];
        for (x, y, px) in rgb.enumerate_pixels() {
            let idx = (x as usize) + (y as usize) * w;
            data[idx] = px[0] as f32 / 255.0;
            data[h * w + idx] = px[1] as f32 / 255.0;
            data[2 * h * w + idx] = px[2] as f32 / 255.0;
        }

        let array = Array4::from_shape_vec((1, 3, h, w), data)
            .context("building CHW tensor")?;

        let mut session = self.session.lock().expect("session mutex poisoned");
        let input_name = session
            .inputs()
            .first()
            .map(|i| i.name().to_owned())
            .unwrap_or_else(|| "input".to_owned());

        let outputs = session
            .run(inputs![input_name.as_str() => TensorRef::from_array_view(&array)?])
            .map_err(|e| anyhow::anyhow!("ONNX vision inference: {e}"))?;

        let (_, flat_slice) = outputs[0]
            .try_extract_tensor::<f32>()
            .map_err(|e| anyhow::anyhow!("extracting vision output: {e}"))?;
        let flat: Vec<f32> = flat_slice.to_vec();

        debug!(output = ?flat, "vision ONNX inference output");

        let linear_x = flat.first().copied().unwrap_or(0.0);
        let angular_z = flat.get(1).copied().unwrap_or(0.0);

        Ok(ActionCommand {
            linear: [linear_x, 0.0, 0.0],
            angular: [0.0, 0.0, angular_z],
            joint_targets: vec![],
        })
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
