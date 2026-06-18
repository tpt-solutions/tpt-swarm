use anyhow::Result;
use tracing::info;

/// Ros2Bridge owns the ROS2 context and node.
/// Requires the `ros2` feature and a sourced ROS2 installation.
pub struct Ros2Bridge {
    #[cfg(feature = "ros2")]
    pub ctx: r2r::Context,
    #[cfg(feature = "ros2")]
    pub node: std::sync::Arc<r2r::Node>,
    node_name: String,
    namespace: String,
}

impl Ros2Bridge {
    pub fn new(node_name: &str, namespace: &str) -> Result<Self> {
        info!(node_name, namespace, "ROS2 bridge initializing");

        #[cfg(feature = "ros2")]
        {
            let ctx = r2r::Context::create()?;
            let node = std::sync::Arc::new(r2r::Node::create(ctx.clone(), node_name, namespace)?);
            info!(node_name, namespace, "ROS2 node created");
            return Ok(Self {
                ctx,
                node,
                node_name: node_name.to_string(),
                namespace: namespace.to_string(),
            });
        }

        #[cfg(not(feature = "ros2"))]
        {
            info!(
                "ROS2 feature disabled — bridge running in mock mode. \
                 Build with --features ros2 for real hardware."
            );
            Ok(Self {
                node_name: node_name.to_string(),
                namespace: namespace.to_string(),
            })
        }
    }

    /// Spin the ROS2 event loop in a background tokio task.
    /// No-op when the `ros2` feature is disabled.
    #[cfg(feature = "ros2")]
    pub fn spin(node: std::sync::Arc<r2r::Node>) {
        tokio::task::spawn_blocking(move || loop {
            node.spin_once(std::time::Duration::from_millis(10));
        });
    }

    #[cfg(not(feature = "ros2"))]
    pub fn spin(_unused: ()) {}
}
