pub mod swarm {
    pub mod v1 {
        tonic::include_proto!("swarm.v1");
    }
}

pub use swarm::v1::*;
