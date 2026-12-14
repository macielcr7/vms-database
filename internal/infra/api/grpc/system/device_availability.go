package system

import (
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func availabilityToProto(a *portssystem.DeviceAvailability) *systempb.DeviceAvailability {
	if a == nil {
		return nil
	}
	out := &systempb.DeviceAvailability{
		IncidentCount: a.IncidentCount, RepeatCount: a.RepeatCount,
		ResolvedCount: a.ResolvedCount, MeanResolutionSeconds: a.MeanResolutionSeconds,
		SampleCount: a.SampleCount, ValidSampleCount: a.ValidSampleCount,
		NoVideoCount: a.NoVideoCount, FrozenCount: a.FrozenCount, DroppedPackets: a.DroppedPackets,
		SampledAvailabilityPercent: a.SampledAvailabilityPercent, QualityPartial: a.QualityPartial,
	}
	if a.LastFailureAt != nil {
		out.LastFailureAt = timestamppb.New(*a.LastFailureAt)
	}
	if a.LastResolutionAt != nil {
		out.LastResolutionAt = timestamppb.New(*a.LastResolutionAt)
	}
	return out
}
