package media

import (
	"context"
	"log/slog"
	"time"

	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

func (h *MediaHandler) WithConversionAlertRecovery(recovery usecasealert.ResolveRecoveredConversionUseCase) *MediaHandler {
	h.ucRecoverAlert = recovery
	return h
}

// Conversion completion alone is insufficient. The original may still be
// needed for repair. Only a successful, generation-fenced cleanup qualifies.
func (h *MediaHandler) recoverConversionAlert(ctx context.Context, kind string, id uint64, deleted *bool, status *string, generation *uint64) {
	if h.ucRecoverAlert.Repo == nil || deleted == nil || !*deleted || status == nil || *status != "completed" ||
		generation == nil || *generation == 0 {
		return
	}
	// Cleanup is already durable. A caller losing the response will see
	// original_deleted on its next attempt and skip this hook entirely.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	err := h.ucRecoverAlert.Execute(ctx, portssystem.ConversionRecovery{
		ResourceType: kind, ResourceID: id, Generation: *generation,
	})
	if err != nil {
		// The cleanup has already committed. Never request a conversion retry for an alert failure.
		slog.WarnContext(ctx, "conversion alert recovery failed", "media_type", kind, "media_id", id, "generation", *generation, "err", err)
	}
}
