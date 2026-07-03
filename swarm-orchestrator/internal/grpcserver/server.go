package grpcserver

import (
	"context"
	"io"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/federated"
	"github.com/tpt-swarm/swarm-orchestrator/internal/taskqueue"
	"github.com/tpt-swarm/swarm-orchestrator/internal/ws"
	pb "github.com/tpt-swarm/swarm-orchestrator/proto/gen"
)

// Server implements all SwarmOS gRPC services.
type Server struct {
	pb.UnimplementedRobotServiceServer
	pb.UnimplementedSkillServiceServer
	pb.UnimplementedFederatedServiceServer
	pb.UnimplementedFleetServiceServer

	db          *gorm.DB
	hub         *ws.Hub
	storagePath string
	fedUpdates  chan<- *db.ModelUpdate
	p2pAddr     string
}

func New(database *gorm.DB, hub *ws.Hub, storagePath string, fedUpdates chan<- *db.ModelUpdate, p2pAddr string) *Server {
	return &Server{
		db:          database,
		hub:         hub,
		storagePath: storagePath,
		fedUpdates:  fedUpdates,
		p2pAddr:     p2pAddr,
	}
}

// ── RobotService ─────────────────────────────────────────────────────────────

func (s *Server) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	caps := req.GetCapabilities()
	if caps == nil {
		return nil, status.Error(codes.InvalidArgument, "capabilities required")
	}

	robotID := caps.RobotId
	if robotID == "" {
		robotID = db.NewID()
	}

	robot := db.Robot{
		ID:           robotID,
		ChassisType:  caps.ChassisType,
		LastSeen:     time.Now(),
		Status:       "idle",
		AgentVersion: req.AgentVersion,
		DOF:          caps.DegreesOfFreedom,
		Sensors:      db.StringSlice(caps.Sensors),
	}

	s.db.Save(&robot)

	return &pb.RegisterResponse{
		AssignedRobotId:  robotID,
		P2PBootstrapAddr: s.p2pAddr,
	}, nil
}

func (s *Server) Heartbeat(ctx context.Context, req *pb.HeartbeatRequest) (*pb.HeartbeatResponse, error) {
	state := req.GetState()
	if state == nil {
		return nil, status.Error(codes.InvalidArgument, "state required")
	}

	updates := map[string]any{
		"last_seen":     time.Now(),
		"status":        robotStatusStr(state.Status),
		"battery_pct":   state.BatteryPercent,
		"is_simulated":  state.IsSimulated,
		"current_skill": state.CurrentSkillId,
	}
	if p := state.Pose; p != nil {
		updates["pose_x"] = p.X
		updates["pose_y"] = p.Y
		updates["pose_yaw"] = p.Yaw
	}

	s.db.Model(&db.Robot{}).Where("id = ?", state.RobotId).Updates(updates)

	// Broadcast telemetry to dashboard WebSocket clients
	s.hub.Broadcast(map[string]any{"type": "robot_state", "data": state})

	// When a robot becomes idle with no pending work, try the task queue.
	if robotStatusStr(state.Status) == "idle" && state.CurrentSkillId == "" {
		taskqueue.DequeueNext(s.db, state.RobotId)
	}

	// Check if orchestrator has a pending skill deploy for this robot
	resp := &pb.HeartbeatResponse{Acknowledged: true}
	var robot db.Robot
	if err := s.db.First(&robot, "id = ?", state.RobotId).Error; err == nil {
		if strings.HasPrefix(robot.CurrentSkill, "pending:") {
			skillID := strings.TrimPrefix(robot.CurrentSkill, "pending:")

			// Hardware compatibility gate: reject before streaming ONNX to agent.
			var skill db.Skill
			if err := s.db.First(&skill, "id = ?", skillID).Error; err == nil {
				if !federated.SkillMatchesRobot(skill, robot) {
					s.db.Model(&db.Deployment{}).
						Where("skill_id = ? AND robot_id = ? AND status = ?", skillID, state.RobotId, "pending").
						Update("status", "failed")
					s.db.Model(&robot).Update("current_skill", "")
					return resp, nil
				}
			}

			resp.Command = &pb.HeartbeatResponse_DeploySkillId{DeploySkillId: skillID}
			s.db.Model(&robot).Update("current_skill", skillID)
		}
	}

	return resp, nil
}

func (s *Server) StreamTelemetry(stream pb.RobotService_StreamTelemetryServer) error {
	for {
		req, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		resp, err := s.Heartbeat(stream.Context(), req)
		if err != nil {
			return err
		}
		if err := stream.Send(resp); err != nil {
			return err
		}
	}
}

// ── SkillService ──────────────────────────────────────────────────────────────

func (s *Server) DeploySkill(req *pb.DeployRequest, stream pb.SkillService_DeploySkillServer) error {
	var skill db.Skill
	if err := s.db.First(&skill, "id = ?", req.SkillId).Error; err != nil {
		return status.Errorf(codes.NotFound, "skill %s not found", req.SkillId)
	}

	f, err := os.Open(skill.ONNXPath)
	if err != nil {
		return status.Errorf(codes.Internal, "opening ONNX file: %v", err)
	}
	defer f.Close()

	info, _ := f.Stat()
	totalBytes := info.Size()
	const chunkSize = 64 * 1024 // 64KB chunks

	buf := make([]byte, chunkSize)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			isLast := err == io.EOF
			if sendErr := stream.Send(&pb.DeployChunk{
				Data:       buf[:n],
				IsLast:     isLast,
				TotalBytes: totalBytes,
			}); sendErr != nil {
				return sendErr
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return status.Errorf(codes.Internal, "reading ONNX: %v", err)
		}
	}
	return nil
}

func (s *Server) AcknowledgeDeploy(ctx context.Context, ack *pb.DeployAck) (*pb.DeployAck, error) {
	depStatus := "active"
	if !ack.Success {
		depStatus = "failed"
	}
	s.db.Model(&db.Deployment{}).
		Where("skill_id = ? AND status = ?", ack.SkillId, "pending").
		Update("status", depStatus)
	return ack, nil
}

func (s *Server) ReportExecution(ctx context.Context, result *pb.SkillExecutionResult) (*pb.DeployAck, error) {
	depStatus := "completed"
	if !result.Success {
		depStatus = "failed"
	}
	s.db.Model(&db.Deployment{}).
		Where("skill_id = ? AND robot_id = ? AND status = ?", result.SkillId, result.RobotId, "active").
		Update("status", depStatus)
	taskqueue.CompleteTask(s.db, result.RobotId, result.SkillId, result.Success)
	return &pb.DeployAck{SkillId: result.SkillId, Success: true}, nil
}

// ── FederatedService ──────────────────────────────────────────────────────────

// robotParticipation returns the effective participation mode for a robot/skill pair.
// Returns "excluded" if the robot lacks hardware capabilities or is in selective mode
// without a matching subscription. Returns ParticipationFull if no subscriptions are
// configured (backward-compatible default).
func (s *Server) robotParticipation(robotID string, skill db.Skill) string {
	var robot db.Robot
	if err := s.db.First(&robot, "id = ?", robotID).Error; err != nil {
		return db.ParticipationFull // unknown robot — be permissive
	}
	if !federated.SkillMatchesRobot(skill, robot) {
		return "excluded"
	}
	var sub db.RobotSkillSubscription
	if err := s.db.Where("robot_id = ? AND skill_id = ?", robotID, skill.ID).First(&sub).Error; err == nil {
		return sub.Participation
	}
	if err := s.db.Where("robot_id = ? AND skill_id = ?", robotID, "*").First(&sub).Error; err == nil {
		return sub.Participation
	}
	// If the robot has any subscriptions (selective mode) but this skill isn't listed, exclude it.
	var count int64
	s.db.Model(&db.RobotSkillSubscription{}).Where("robot_id = ?", robotID).Count(&count)
	if count > 0 {
		return "excluded"
	}
	return db.ParticipationFull
}

func (s *Server) SubmitUpdate(ctx context.Context, req *pb.SubmitUpdateRequest) (*pb.SubmitUpdateResponse, error) {
	u := req.GetUpdate()
	if u == nil {
		return nil, status.Error(codes.InvalidArgument, "update required")
	}

	// Gate: reject if this robot is receive-only or excluded for this skill.
	if u.RobotId != "" {
		var skill db.Skill
		if err := s.db.First(&skill, "id = ?", u.SkillId).Error; err == nil {
			p := s.robotParticipation(u.RobotId, skill)
			if p == db.ParticipationReceiveOnly || p == "excluded" {
				return &pb.SubmitUpdateResponse{Accepted: false}, nil
			}
		}
	}

	// Find or create open aggregation round for this skill
	var round db.AggregationRound
	now := time.Now()
	result := s.db.Where("skill_id = ? AND status = ?", u.SkillId, "collecting").First(&round)
	if result.Error != nil {
		round = db.AggregationRound{
			ID:              db.NewID(),
			SkillID:         u.SkillId,
			Status:          "collecting",
			UpdatesRequired: 2,
			WindowOpenAt:    now,
			WindowCloseAt:   now.Add(60 * time.Second),
		}
		s.db.Create(&round)
	}

	update := &db.ModelUpdate{
		ID:                 db.NewID(),
		SkillID:            u.SkillId,
		RobotID:            u.RobotId,
		BaseVersion:        u.BaseVersion,
		AggregationRoundID: round.ID,
		GradientDelta:      u.GradientDelta,
		NumTrainingSamples: u.NumTrainingSamples,
		LocalLoss:          u.LocalLoss,
		Timestamp:          now,
	}
	s.db.Create(update)
	s.db.Model(&round).UpdateColumn("updates_received", gorm.Expr("updates_received + 1"))

	// Signal the federated aggregator
	select {
	case s.fedUpdates <- update:
	default:
	}

	return &pb.SubmitUpdateResponse{
		UpdateId:           update.ID,
		Accepted:           true,
		AggregationRoundId: round.ID,
	}, nil
}

func (s *Server) GetAggregatedUpdate(ctx context.Context, req *pb.GetAggregatedUpdateRequest) (*pb.AggregatedUpdate, error) {
	var round db.AggregationRound
	if err := s.db.Where("skill_id = ? AND status = ?", req.SkillId, "complete").
		Order("completed_at DESC").First(&round).Error; err != nil {
		return nil, status.Errorf(codes.NotFound, "no completed round for skill %s", req.SkillId)
	}
	return &pb.AggregatedUpdate{
		AggregationId:   round.ID,
		SkillId:         round.SkillID,
		NewVersion:      round.NewVersion,
		NumContributors: int32(round.NumContributors),
		AggregateLoss:   round.AggregateLoss,
	}, nil
}

func (s *Server) StreamAggregatedUpdates(req *pb.GetAggregatedUpdateRequest, stream pb.FederatedService_StreamAggregatedUpdatesServer) error {
	// Robots identify themselves via gRPC metadata "robot-id" so the server can
	// apply subscription and capability filters without a proto schema change.
	robotID := ""
	if md, ok := metadata.FromIncomingContext(stream.Context()); ok {
		if vals := md.Get("robot-id"); len(vals) > 0 {
			robotID = vals[0]
		}
	}

	// Early capability gate: if the robot can't run this skill at all, reject immediately.
	if robotID != "" && req.SkillId != "" {
		var skill db.Skill
		if err := s.db.First(&skill, "id = ?", req.SkillId).Error; err == nil {
			if s.robotParticipation(robotID, skill) == "excluded" {
				return status.Errorf(codes.PermissionDenied, "robot %s not eligible for skill %s", robotID, req.SkillId)
			}
		}
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	lastVersion := req.CurrentVersion

	for {
		select {
		case <-stream.Context().Done():
			return nil
		case <-ticker.C:
			var round db.AggregationRound
			if err := s.db.Where("skill_id = ? AND status = ? AND new_version != ?",
				req.SkillId, "complete", lastVersion).
				Order("completed_at DESC").First(&round).Error; err != nil {
				continue
			}
			lastVersion = round.NewVersion
			if err := stream.Send(&pb.AggregatedUpdate{
				AggregationId:   round.ID,
				SkillId:         round.SkillID,
				NewVersion:      round.NewVersion,
				NumContributors: int32(round.NumContributors),
				AggregateLoss:   round.AggregateLoss,
			}); err != nil {
				return err
			}
		}
	}
}

// ── FleetService ──────────────────────────────────────────────────────────────

func (s *Server) GetFleetStatus(ctx context.Context, _ *pb.FleetStatusRequest) (*pb.FleetStatus, error) {
	var robots []db.Robot
	s.db.Find(&robots)

	fs := &pb.FleetStatus{TimestampMs: time.Now().UnixMilli()}
	now := time.Now()
	for _, r := range robots {
		fs.TotalRobots++
		if r.IsSimulated {
			fs.SimulatedRobots++
		}
		if now.Sub(r.LastSeen) <= 10*time.Second {
			fs.OnlineRobots++
			switch r.Status {
			case "idle":
				fs.IdleRobots++
			case "executing_skill":
				fs.ExecutingRobots++
			case "error":
				fs.ErrorRobots++
			}
		}
	}
	return fs, nil
}

func (s *Server) BroadcastCommand(ctx context.Context, cmd *pb.FleetCommand) (*pb.FleetCommandResponse, error) {
	var affected int64
	switch cmd.Type {
	case pb.FleetCommandType_FLEET_CMD_EMERGENCY_STOP, pb.FleetCommandType_FLEET_CMD_STOP_ALL:
		s.db.Model(&db.Deployment{}).Where("status = ?", "active").Update("status", "failed")
		s.db.Model(&db.Robot{}).Where("status = ?", "executing_skill").Count(&affected)
		s.db.Model(&db.Robot{}).Where("status = ?", "executing_skill").
			Updates(map[string]any{"status": "idle", "current_skill": ""})
	}
	return &pb.FleetCommandResponse{
		CommandId:          cmd.CommandId,
		RobotsAcknowledged: int32(affected),
	}, nil
}

// GetAggregationRound returns the most recent aggregation round for the given skill.
func (s *Server) GetAggregationRound(ctx context.Context, req *pb.GetAggregationRoundRequest) (*pb.AggregationRound, error) {
	var round db.AggregationRound
	if err := s.db.Where("skill_id = ?", req.SkillId).
		Order("window_open_at DESC").First(&round).Error; err != nil {
		return nil, status.Errorf(codes.NotFound, "no round for skill %s", req.SkillId)
	}
	return &pb.AggregationRound{
		RoundId:         round.ID,
		SkillId:         round.SkillID,
		UpdatesReceived: int32(round.UpdatesReceived),
		UpdatesRequired: int32(round.UpdatesRequired),
		WindowOpenMs:    round.WindowOpenAt.UnixMilli(),
		WindowCloseMs:   round.WindowCloseAt.UnixMilli(),
		Status:          roundStatusProto(round.Status),
	}, nil
}

func roundStatusProto(s string) pb.AggregationRoundStatus {
	switch s {
	case "aggregating":
		return pb.AggregationRoundStatus_ROUND_AGGREGATING
	case "complete":
		return pb.AggregationRoundStatus_ROUND_COMPLETE
	case "failed":
		return pb.AggregationRoundStatus_ROUND_FAILED
	default:
		return pb.AggregationRoundStatus_ROUND_COLLECTING
	}
}

func robotStatusStr(s pb.RobotStatus) string {
	switch s {
	case pb.RobotStatus_ROBOT_STATUS_IDLE:
		return "idle"
	case pb.RobotStatus_ROBOT_STATUS_EXECUTING_SKILL:
		return "executing_skill"
	case pb.RobotStatus_ROBOT_STATUS_ERROR:
		return "error"
	case pb.RobotStatus_ROBOT_STATUS_CHARGING:
		return "charging"
	default:
		return "unknown"
	}
}
