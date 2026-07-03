// mock-agent simulates a SwarmOS robot agent with synthetic telemetry.
// It registers with the orchestrator, sends heartbeats, handles skill deploy
// commands with fake execution, and reports completion.
// Usage: go run ./tools/mock-agent/ --orchestrator http://localhost:9090 --count 3
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/tpt-swarm/swarm-orchestrator/proto/gen"
)

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr}).With().Timestamp().Logger()

	orch := flag.String("orchestrator", "localhost:9090", "orchestrator gRPC address")
	count := flag.Int("count", 3, "number of mock robots to spawn")
	chassis := flag.String("chassis", "generic_biped", "robot chassis type")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	conn, err := grpc.NewClient(*orch,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatal().Err(err).Msg("connecting to orchestrator")
	}
	defer conn.Close()

	var wg sync.WaitGroup
	for i := 0; i < *count; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			runMockRobot(ctx, conn, idx, *chassis)
		}(i)
	}

	wg.Wait()
	log.Info().Msg("all mock agents stopped")
}

func runMockRobot(ctx context.Context, conn *grpc.ClientConn, idx int, chassis string) {
	robotClient := pb.NewRobotServiceClient(conn)
	skillClient := pb.NewSkillServiceClient(conn)

	// Register
	caps := &pb.RobotCapabilities{
		ChassisType:      chassis,
		DegreesOfFreedom: 14,
		Sensors:          []string{"camera", "lidar", "imu"},
		MaxPayloadKg:     5.0,
		FlightCapable:    chassis == "generic_drone",
	}
	resp, err := robotClient.Register(ctx, &pb.RegisterRequest{
		Capabilities: caps,
		AgentVersion: "mock-1.0.0",
	})
	if err != nil {
		log.Error().Err(err).Int("idx", idx).Msg("registration failed")
		return
	}
	robotID := resp.AssignedRobotId
	log.Info().Str("robot_id", robotID).Int("idx", idx).Msg("mock robot registered")

	// Synthetic state
	battery := 80.0 + rand.Float64()*20
	poseX := float64(idx)*2.0 - float64(3)
	poseY := 0.0
	poseYaw := 0.0
	status := pb.RobotStatus_ROBOT_STATUS_IDLE
	currentSkill := ""
	skillStart := time.Time{}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Drain battery slowly
			battery -= 0.01 + rand.Float64()*0.02
			if battery < 5 {
				battery = 95 // recharge cycle
			}

			// Random walk when idle
			if status == pb.RobotStatus_ROBOT_STATUS_IDLE {
				poseX += (rand.Float64() - 0.5) * 0.05
				poseY += (rand.Float64() - 0.5) * 0.05
				poseYaw += (rand.Float64() - 0.5) * 0.02
				poseYaw = math.Mod(poseYaw, 2*math.Pi)
			}

			// Fake skill completion after 10s
			if status == pb.RobotStatus_ROBOT_STATUS_EXECUTING_SKILL && !skillStart.IsZero() {
				if time.Since(skillStart) > 10*time.Second {
					skillClient.ReportExecution(ctx, &pb.SkillExecutionResult{ //nolint:errcheck
						SkillId:         currentSkill,
						RobotId:         robotID,
						Success:         true,
						DurationSeconds: float32(time.Since(skillStart).Seconds()),
						TimestampMs:     time.Now().UnixMilli(),
					})
					log.Info().Str("robot_id", robotID).Str("skill_id", currentSkill).Msg("skill execution completed")
					status = pb.RobotStatus_ROBOT_STATUS_IDLE
					currentSkill = ""
					skillStart = time.Time{}
				}
			}

			state := &pb.RobotState{
				RobotId:        robotID,
				Status:         status,
				BatteryPercent: float32(battery),
				IsSimulated:    true,
				CurrentSkillId: currentSkill,
				Pose: &pb.RobotPose{
					X:   poseX,
					Y:   poseY,
					Yaw: poseYaw,
				},
			}

			hbResp, err := robotClient.Heartbeat(ctx, &pb.HeartbeatRequest{State: state})
			if err != nil {
				log.Warn().Err(err).Str("robot_id", robotID).Msg("heartbeat failed")
				continue
			}

			if cmd := hbResp.Command; cmd != nil {
				switch c := cmd.(type) {
				case *pb.HeartbeatResponse_DeploySkillId:
					skillID := c.DeploySkillId
					log.Info().Str("robot_id", robotID).Str("skill_id", skillID).Msg("deploy command received")
					// Fake acknowledge
					skillClient.AcknowledgeDeploy(ctx, &pb.DeployAck{ //nolint:errcheck
						SkillId: skillID,
						Success: true,
					})
					status = pb.RobotStatus_ROBOT_STATUS_EXECUTING_SKILL
					currentSkill = skillID
					skillStart = time.Now()

				case *pb.HeartbeatResponse_CancelSkillId:
					log.Info().Str("robot_id", robotID).Str("skill_id", c.CancelSkillId).Msg("cancel command received")
					status = pb.RobotStatus_ROBOT_STATUS_IDLE
					currentSkill = ""
					skillStart = time.Time{}
				}
			}

			log.Debug().
				Str("robot_id", robotID).
				Float64("battery", battery).
				Str("status", fmt.Sprintf("%v", status)).
				Msg("heartbeat sent")
		}
	}
}
