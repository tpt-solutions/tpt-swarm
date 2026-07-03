use anyhow::{Context, Result};
use serde::{Deserialize, Serialize};
use std::path::Path;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TensorSpec {
    pub name: String,
    pub shape: Vec<i64>,
    pub dtype: String, // "float32", "float64", "int64"
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct HardwareRequirements {
    pub min_dof: u32,
    pub sensors: Vec<String>,
    #[serde(default)]
    pub requires_flight: bool,
    #[serde(default = "default_battery")]
    pub min_battery_percent: f32,
}

fn default_battery() -> f32 {
    10.0
}

fn default_input_type() -> String {
    "sensor".to_string()
}

/// Describes a single runtime parameter a skill can accept at deploy time.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ParamSpec {
    pub name: String,
    /// "string" | "float" | "int" | "bool"
    #[serde(default = "default_param_type")]
    pub param_type: String,
    #[serde(default)]
    pub default_value: String,
    #[serde(default)]
    pub description: String,
    #[serde(default)]
    pub required: bool,
}

fn default_param_type() -> String {
    "string".to_string()
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SkillManifest {
    pub name: String,
    pub version: String,
    #[serde(default)]
    pub description: String,
    pub input_schema: Vec<TensorSpec>,
    pub output_schema: Vec<TensorSpec>,
    pub hardware_requirements: HardwareRequirements,
    #[serde(default)]
    pub author: String,
    /// "sensor" (default) | "vision" | "multimodal"
    #[serde(default = "default_input_type")]
    pub input_type: String,
    /// Runtime parameters the skill accepts; populated by operator at deploy time.
    #[serde(default)]
    pub params_schema: Vec<ParamSpec>,
}

impl SkillManifest {
    pub fn from_file(path: impl AsRef<Path>) -> Result<Self> {
        let content = std::fs::read_to_string(path.as_ref())
            .with_context(|| format!("reading manifest {:?}", path.as_ref()))?;
        serde_yaml::from_str(&content).context("parsing manifest YAML")
    }

    pub fn from_bytes(bytes: &[u8]) -> Result<Self> {
        serde_yaml::from_slice(bytes).context("parsing manifest YAML")
    }

    /// Check whether this robot's capabilities satisfy the skill requirements.
    pub fn compatible_with(&self, sensors: &[String], dof: u32, can_fly: bool) -> bool {
        if dof < self.hardware_requirements.min_dof {
            return false;
        }
        if self.hardware_requirements.requires_flight && !can_fly {
            return false;
        }
        self.hardware_requirements
            .sensors
            .iter()
            .all(|req| sensors.contains(req))
    }
}
