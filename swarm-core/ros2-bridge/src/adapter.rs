use anyhow::Result;
use async_trait::async_trait;
use proto_gen::{JointState, Pose, RobotCapabilities, RobotState, RobotStatus};

/// Raw sensor data collected from ROS2 topics in one timestep.
#[derive(Debug, Clone)]
pub struct SensorObservation {
    pub joint_states: Vec<JointState>,
    pub pose: Pose,
    pub battery_percent: f32,
    /// Flattened f32 tensor for ONNX inference input
    pub observation_tensor: Vec<f32>,
    pub timestamp_ms: i64,
}

/// Action output from the skill executor, to be written back to ROS2.
#[derive(Debug, Clone)]
pub struct ActionCommand {
    /// Linear velocity [x, y, z] in m/s
    pub linear: [f32; 3],
    /// Angular velocity [roll, pitch, yaw] in rad/s
    pub angular: [f32; 3],
    /// Per-joint target positions (for arms/grippers)
    pub joint_targets: Vec<(String, f64)>,
}

/// Hardware adapter trait. Implement this for each robot chassis to bridge
/// ROS2 messages ↔ the SwarmOS observation/action format.
#[async_trait]
pub trait RobotAdapter: Send + Sync + 'static {
    /// Unique chassis identifier (e.g. "boston_dynamics_spot", "generic_biped")
    fn chassis_type(&self) -> &str;

    /// Declare what this robot can do (sensors, DOF, etc.)
    fn capabilities(&self) -> RobotCapabilities;

    /// Build a SwarmOS RobotState from the latest ROS2 topic data.
    async fn poll_state(&self) -> Result<SensorObservation>;

    /// Write an ActionCommand back to ROS2 (cmd_vel, joint commands, etc.)
    async fn apply_action(&self, cmd: ActionCommand) -> Result<()>;

    /// Capture a single compressed JPEG frame from the robot's primary camera.
    /// Returns `None` if this chassis has no camera or the image is unavailable.
    /// The default implementation returns `None` (sensor-only robots).
    async fn capture_image(&self) -> Option<Vec<u8>> {
        None
    }

    /// Build the proto RobotState for heartbeat reporting.
    async fn robot_state(&self, robot_id: &str, skill_id: Option<&str>) -> Result<RobotState> {
        let obs = self.poll_state().await?;
        Ok(RobotState {
            robot_id: robot_id.to_string(),
            chassis_type: self.chassis_type().to_string(),
            status: if skill_id.is_some() {
                RobotStatus::ExecutingSkill as i32
            } else {
                RobotStatus::Idle as i32
            },
            battery_percent: obs.battery_percent,
            joint_states: obs.joint_states,
            pose: Some(obs.pose),
            current_skill_id: skill_id.unwrap_or("").to_string(),
            is_simulated: false,
            timestamp_ms: obs.timestamp_ms,
        })
    }
}
