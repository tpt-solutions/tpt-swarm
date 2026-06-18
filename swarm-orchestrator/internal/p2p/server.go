package p2p

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"time"

	"github.com/libp2p/go-libp2p"
	pubsub "github.com/libp2p/go-libp2p-pubsub"
	pb "github.com/libp2p/go-libp2p-pubsub/pb"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/multiformats/go-multiaddr"
	"github.com/rs/zerolog/log"
)

const skillUpdatesTopic = "swarm/skill-updates"

// ModelUpdateMessage mirrors the Rust p2p types for cross-language compatibility.
type ModelUpdateMessage struct {
	UpdateID           string  `json:"update_id"`
	SkillID            string  `json:"skill_id"`
	RobotID            string  `json:"robot_id"`
	BaseVersion        string  `json:"base_version"`
	GradientDeltaB64   string  `json:"gradient_delta_b64"`
	NumTrainingSamples uint32  `json:"num_training_samples"`
	LocalLoss          float32 `json:"local_loss"`
	TimestampMs        int64   `json:"timestamp_ms"`
}

type Server struct {
	host   host.Host
	pubsub *pubsub.PubSub
	topic  *pubsub.Topic
	sub    *pubsub.Subscription
	Inbound chan ModelUpdateMessage
}

func NewServer(ctx context.Context, listenAddr string) (*Server, error) {
	addr, err := multiaddr.NewMultiaddr(listenAddr)
	if err != nil {
		return nil, err
	}

	h, err := libp2p.New(
		libp2p.ListenAddrs(addr),
		libp2p.NATPortMap(),
	)
	if err != nil {
		return nil, err
	}

	ps, err := pubsub.NewGossipSub(ctx, h,
		pubsub.WithMessageIdFn(func(msg *pb.Message) string {
			h := fnv.New64a()
			h.Write(msg.Data)
			return string(h.Sum(nil))
		}),
	)
	if err != nil {
		return nil, err
	}

	topic, err := ps.Join(skillUpdatesTopic)
	if err != nil {
		return nil, err
	}

	sub, err := topic.Subscribe()
	if err != nil {
		return nil, err
	}

	log.Info().Str("peer_id", h.ID().String()).Strs("addrs", func() []string {
		var addrs []string
		for _, a := range h.Addrs() {
			addrs = append(addrs, a.String())
		}
		return addrs
	}()).Msg("P2P gossip server started")

	srv := &Server{
		host:    h,
		pubsub:  ps,
		topic:   topic,
		sub:     sub,
		Inbound: make(chan ModelUpdateMessage, 64),
	}

	go srv.receiveLoop(ctx)

	return srv, nil
}

func (s *Server) receiveLoop(ctx context.Context) {
	for {
		msg, err := s.sub.Next(ctx)
		if err != nil {
			return
		}
		var update ModelUpdateMessage
		if err := json.Unmarshal(msg.Data, &update); err != nil {
			continue
		}
		select {
		case s.Inbound <- update:
		default:
		}
	}
}

func (s *Server) Publish(ctx context.Context, update ModelUpdateMessage) error {
	data, err := json.Marshal(update)
	if err != nil {
		return err
	}
	return s.topic.Publish(ctx, data)
}

func (s *Server) Addrs() []string {
	var addrs []string
	for _, a := range s.host.Addrs() {
		addrs = append(addrs, a.String()+"/p2p/"+s.host.ID().String())
	}
	return addrs
}

// PeerCount returns the number of peers subscribed to the skill-updates topic.
func (s *Server) PeerCount() int {
	return len(s.pubsub.ListPeers(skillUpdatesTopic))
}

// HealthTicker emits gossip network health to the WebSocket hub every 5s.
func (s *Server) HealthTicker(ctx context.Context, broadcast func(any)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			broadcast(map[string]any{
				"type":       "p2p_health",
				"peer_count": s.PeerCount(),
				"addrs":      s.Addrs(),
			})
		}
	}
}
