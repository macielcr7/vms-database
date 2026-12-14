package media

import (
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func mediaTimeWindow(from, to *timestamppb.Timestamp) (*portsmedia.TimeWindow, error) {
	if from == nil && to == nil {
		return nil, nil
	}
	if !from.IsValid() || !to.IsValid() {
		return nil, status.Error(codes.InvalidArgument, "from and to must both be valid timestamps")
	}
	return &portsmedia.TimeWindow{From: from.AsTime(), To: to.AsTime()}, nil
}
