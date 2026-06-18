use anyhow::Result;
use async_trait::async_trait;
use std::sync::Arc;
use tokio::sync::RwLock;
use tracing::debug;

use proto_gen::{JointState, Pose, RobotCapabilities};

use crate::adapter::{ActionCommand, RobotAdapter, SensorObservation};

#[derive(Debug, Default, Clone)]
struct SharedState {
    joint_states: Vec<JointState>,
    pose: Pose,
    battery_percent: f32,
}

/// Generic differential-drive adapter.
///
/// With `ros2` feature: subscribes to real ROS2 topics.
/// Without it: returns simulated/mock sensor values so the rest of the
/// stack (gRPC, skill executor, fed-client) can be developed and tested
/// without a physical robot or ROS2 installation.
pub struct DifferentialDriveAdapter {
    robot_name: String,
    state: Arc<RwLock<SharedState>>,
    #[cfg(feature = "ros2")]
    node: Arc<r2r::Node>,
    #[cfg(feature = "ros2")]
    cmd_vel_pub: r2r::Publisher<r2r::geometry_msgs::msg::Twist>,
}

impl DifferentialDriveAdapter {
    #[cfg(feature = "ros2")]
    pub fn new(node: Arc<r2r::Node>, robot_name: impl Into<String>) -> Result<Self> {
        let robot_name = robot_name.into();
        let state = Arc::new(RwLock::new(SharedState::default()));
        let cmd_vel_pub = node.create_publisher::<r2r::geometry_msgs::msg::Twist>(
            &format!("/{}/cmd_vel", robot_name),
            r2r::QosProfile::default(),
        )?;
        Ok(Self { robot_name, state, node, cmd_vel_pub })
    }

    #[cfg(not(feature = "ros2"))]
    pub fn new(robot_name: impl Into<String>) -> Result<Self> {
        Ok(Self {
            robot_name: robot_name.into(),
            state: Arc::new(RwLock::new(SharedState::default())),
        })
    }

    /// Start ROS2 subscriber tasks. No-op without the `ros2` feature.
    #[cfg(feature = "ros2")]
    pub async fn start_subscribers(&self) -> Result<()> {
        let robot_name = self.robot_name.clone();
        let node = self.node.clone();

        // Joint states
        let mut joint_sub = node.subscribe::<r2r::sensor_msgs::msg::JointState>(
            &format!("/{}/joint_states", robot_name),
            r2r::QosProfile::sensor_data(),
        )?;
        let state_j = self.state.clone();
        tokio::spawn(async move {
            while let Some(msg) = joint_sub.next().await {
                let joints: Vec<JointState> = msg
                    .name.iter()
                    .zip(msg.position.iter())
                    .zip(msg.velocity.iter())
                    .zip(msg.effort.iter())
                    .map(|(((name, &pos), &vel), &eff)| JointState {
                        name: name.clone(),
                        position: pos,
                        velocity: vel,
                        effort: eff,
                    })
                    .collect();
                state_j.write().await.joint_states = joints;
            }
        });

        // Odometry
        let mut odom_sub = node.subscribe::<r2r::nav_msgs::msg::Odometry>(
            &format!("/{}/odom", robot_name),
            r2r::QosProfile::sensor_data(),
        )?;
        let state_o = self.state.clone();
        tokio::spawn(async move {
            while let Some(msg) = odom_sub.next().await {
                let p = &msg.pose.pose.position;
                let o = &msg.pose.pose.orientation;
                let yaw = 2.0 * (o.w * o.z + o.x * o.y)
                    .atan2(1.0 - 2.0 * (o.y * o.y + o.z * o.z));
                state_o.write().await.pose = Pose {
                    x: p.x, y: p.y, z: p.z,
                    roll: 0.0, pitch: 0.0, yaw,
                };
            }
        });

        // Battery
        let mut batt_sub = node.subscribe::<r2r::sensor_msgs::msg::BatteryState>(
            &format!("/{}/battery_state", robot_name),
            r2r::QosProfile::sensor_data(),
        )?;
        let state_b = self.state.clone();
        tokio::spawn(async move {
            while let Some(msg) = batt_sub.next().await {
                state_b.write().await.battery_percent = msg.percentage * 100.0;
            }
        });

        Ok(())
    }

    #[cfg(not(feature = "ros2"))]
    pub async fn start_subscribers(&self) -> Result<()> {
        // Spin up a mock sensor data generator so other components have
        // non-zero values to work with during development/testing.
        let state = self.state.clone();
        tokio::spawn(async move {
            let mut t = 0.0f32;
            let mut interval = tokio::time::interval(std::time::Duration::from_millis(100));
            loop {
                interval.tick().await;
                t += 0.1;
                let mut s = state.write().await;
                s.battery_percent = 80.0 - (t * 0.01).min(30.0);
                s.pose.x = (t * 0.05).sin() as f64;
                s.pose.y = (t * 0.05).cos() as f64;
                s.pose.yaw = t as f64 * 0.02;
                s.joint_states = vec![
                    JointState { name: "left_hip".into(), position: (t * 0.5).sin() as f64, velocity: 0.5, effort: 10.0 },
                    JointState { name: "right_hip".into(), position: -(t * 0.5).sin() as f64, velocity: 0.5, effort: 10.0 },
                ];
                debug!("mock sensor update t={}", t);
            }
        });
        Ok(())
    }
}

#[async_trait]
impl RobotAdapter for DifferentialDriveAdapter {
    fn chassis_type(&self) -> &str {
        "generic_differential_drive"
    }

    fn capabilities(&self) -> RobotCapabilities {
        RobotCapabilities {
            robot_id: String::new(),
            chassis_type: self.chassis_type().to_string(),
            degrees_of_freedom: 2,
            sensors: vec!["imu".into(), "lidar".into(), "camera".into()],
            supported_skills: vec![],
            max_payload_kg: 10.0,
            can_fly: false,
        }
    }

    async fn poll_state(&self) -> Result<SensorObservation> {
        let state = self.state.read().await;
        let joints = state.joint_states.clone();
        let mut tensor: Vec<f32> = joints
            .iter()
            .flat_map(|j| [j.position as f32, j.velocity as f32])
            .collect();
        tensor.push(state.pose.x as f32);
        tensor.push(state.pose.y as f32);
        tensor.push(state.pose.yaw as f32);

        Ok(SensorObservation {
            joint_states: joints,
            pose: state.pose.clone(),
            battery_percent: state.battery_percent,
            observation_tensor: tensor,
            timestamp_ms: chrono::Utc::now().timestamp_millis(),
        })
    }

    async fn apply_action(&self, cmd: ActionCommand) -> Result<()> {
        #[cfg(feature = "ros2")]
        {
            let twist = r2r::geometry_msgs::msg::Twist {
                linear: r2r::geometry_msgs::msg::Vector3 {
                    x: cmd.linear[0] as f64,
                    y: cmd.linear[1] as f64,
                    z: cmd.linear[2] as f64,
                },
                angular: r2r::geometry_msgs::msg::Vector3 {
                    x: cmd.angular[0] as f64,
                    y: cmd.angular[1] as f64,
                    z: cmd.angular[2] as f64,
                },
            };
            self.cmd_vel_pub.publish(&twist)?;
        }

        #[cfg(not(feature = "ros2"))]
        {
            debug!(
                "mock cmd_vel: linear=({:.2},{:.2},{:.2}) angular=({:.2},{:.2},{:.2})",
                cmd.linear[0], cmd.linear[1], cmd.linear[2],
                cmd.angular[0], cmd.angular[1], cmd.angular[2],
            );
        }

        Ok(())
    }
}
