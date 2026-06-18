use anyhow::{Context, Result};
use futures::StreamExt;
use libp2p::{
    gossipsub::{self, IdentTopic, MessageAuthenticity, ValidationMode},
    identity::Keypair,
    mdns,
    noise, yamux,
    swarm::{NetworkBehaviour, SwarmEvent},
    Multiaddr, SwarmBuilder,
};
use std::collections::hash_map::DefaultHasher;
use std::hash::{Hash, Hasher};
use std::time::Duration;
use tokio::sync::mpsc;
use tracing::{debug, info, warn};

use crate::types::ModelUpdateMessage;

const SKILL_UPDATES_TOPIC: &str = "swarm/skill-updates";

#[derive(NetworkBehaviour)]
struct SwarmBehaviour {
    gossipsub: gossipsub::Behaviour,
    mdns: mdns::tokio::Behaviour,
}

/// P2P gossip client for SwarmOS agents.
pub struct SwarmGossipClient {
    publish_tx: mpsc::Sender<ModelUpdateMessage>,
}

impl SwarmGossipClient {
    pub async fn start(
        keypair: Keypair,
        listen_addr: Multiaddr,
        bootstrap_peers: Vec<Multiaddr>,
    ) -> Result<(Self, mpsc::Receiver<ModelUpdateMessage>)> {
        let (inbound_tx, inbound_rx) = mpsc::channel::<ModelUpdateMessage>(64);
        let (publish_tx, mut publish_rx) = mpsc::channel::<ModelUpdateMessage>(64);

        let topic = IdentTopic::new(SKILL_UPDATES_TOPIC);

        tokio::spawn(async move {
            if let Err(e) = run_swarm(keypair, listen_addr, bootstrap_peers, topic, inbound_tx, &mut publish_rx).await {
                warn!(error = %e, "P2P swarm error");
            }
        });

        Ok((Self { publish_tx }, inbound_rx))
    }

    pub async fn publish(&self, update: ModelUpdateMessage) -> Result<()> {
        self.publish_tx.send(update).await.context("publish channel closed")
    }
}

async fn run_swarm(
    keypair: Keypair,
    listen_addr: Multiaddr,
    bootstrap_peers: Vec<Multiaddr>,
    topic: IdentTopic,
    inbound_tx: mpsc::Sender<ModelUpdateMessage>,
    publish_rx: &mut mpsc::Receiver<ModelUpdateMessage>,
) -> Result<()> {
    let mut swarm = SwarmBuilder::with_existing_identity(keypair)
        .with_tokio()
        .with_tcp(
            libp2p::tcp::Config::default(),
            noise::Config::new,
            yamux::Config::default,
        )?
        .with_behaviour(|key| {
            let message_id_fn = |message: &gossipsub::Message| {
                let mut s = DefaultHasher::new();
                message.data.hash(&mut s);
                gossipsub::MessageId::from(s.finish().to_string())
            };

            let gossipsub_config = gossipsub::ConfigBuilder::default()
                .heartbeat_interval(Duration::from_secs(1))
                .validation_mode(ValidationMode::Strict)
                .message_id_fn(message_id_fn)
                .build()
                .expect("valid gossipsub config");

            let gossipsub = gossipsub::Behaviour::new(
                MessageAuthenticity::Signed(key.clone()),
                gossipsub_config,
            )
            .expect("gossipsub behaviour");

            let mdns = mdns::tokio::Behaviour::new(
                mdns::Config::default(),
                key.public().to_peer_id(),
            )
            .expect("mdns behaviour");

            SwarmBehaviour { gossipsub, mdns }
        })?
        .build();

    swarm.behaviour_mut().gossipsub.subscribe(&topic)?;
    swarm.listen_on(listen_addr)?;

    for peer_addr in bootstrap_peers {
        swarm.dial(peer_addr)?;
    }

    info!("P2P gossip client started, topic = {}", SKILL_UPDATES_TOPIC);

    loop {
        tokio::select! {
            event = swarm.next() => {
                match event {
                    Some(SwarmEvent::Behaviour(SwarmBehaviourEvent::Gossipsub(
                        gossipsub::Event::Message { message, .. }
                    ))) => {
                        match serde_json::from_slice::<ModelUpdateMessage>(&message.data) {
                            Ok(update) => {
                                debug!(skill_id = %update.skill_id, "received P2P model update");
                                let _ = inbound_tx.send(update).await;
                            }
                            Err(e) => warn!(error = %e, "malformed P2P message"),
                        }
                    }
                    Some(SwarmEvent::Behaviour(SwarmBehaviourEvent::Mdns(
                        mdns::Event::Discovered(peers)
                    ))) => {
                        for (peer_id, addr) in peers {
                            info!(peer = %peer_id, addr = %addr, "mDNS peer discovered");
                            swarm.behaviour_mut().gossipsub.add_explicit_peer(&peer_id);
                        }
                    }
                    _ => {}
                }
            }
            Some(update) = publish_rx.recv() => {
                let data = serde_json::to_vec(&update)?;
                swarm.behaviour_mut().gossipsub.publish(topic.clone(), data)?;
                debug!(skill_id = %update.skill_id, "published P2P model update");
            }
        }
    }
}
