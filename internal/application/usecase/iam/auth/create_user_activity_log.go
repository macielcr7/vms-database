package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type CreateUserActivityLogInput struct {
	UserID       uint64
	Action       string
	ResourceType string
	ResourceID   uint64
	DetailsJSON  string
	IPAddress    string
	UserAgent    string
	SessionID    string
}

type CreateUserActivityLogUseCase struct {
	Repo portsiam.ActivityLogRepository
}

func (uc CreateUserActivityLogUseCase) Execute(ctx context.Context, in CreateUserActivityLogInput) (uint64, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: activity log repo is required", ErrInvalidInput)
	}
	in.Action = strings.TrimSpace(in.Action)
	in.ResourceType = strings.TrimSpace(in.ResourceType)
	in.DetailsJSON = strings.TrimSpace(in.DetailsJSON)
	in.IPAddress = strings.TrimSpace(in.IPAddress)
	in.UserAgent = strings.TrimSpace(in.UserAgent)
	in.SessionID = strings.TrimSpace(in.SessionID)

	if in.Action == "" {
		return 0, fmt.Errorf("%w: action is required", ErrInvalidInput)
	}
	if in.ResourceType == "" {
		return 0, fmt.Errorf("%w: resource_type is required", ErrInvalidInput)
	}
	if in.DetailsJSON != "" && !json.Valid([]byte(in.DetailsJSON)) {
		return 0, fmt.Errorf("%w: details_json must be valid json", ErrInvalidInput)
	}

	return uc.Repo.CreateUserActivityLog(ctx, portsiam.UserActivityLogCreateParams{
		UserID:       in.UserID,
		Action:       in.Action,
		ResourceType: in.ResourceType,
		ResourceID:   in.ResourceID,
		DetailsJSON:  in.DetailsJSON,
		IPAddress:    in.IPAddress,
		UserAgent:    in.UserAgent,
		SessionID:    in.SessionID,
	})
}
