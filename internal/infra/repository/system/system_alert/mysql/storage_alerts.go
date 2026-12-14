package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type storageAlertResource struct {
	kind    string
	id      uint64
	channel uint32
}

type storageAlertEvidence struct {
	resource                  storageAlertResource
	catalogUpdatedAt          time.Time
	failing                   bool
	window                    time.Duration
	alertType, title, message string
}

type storageAlertState struct {
	alertID uint64
	pending domainsystem.StorageConfirmation
}

func diskAlertMessage(dvrID uint64, storage domainsystem.DeviceStorage) string {
	switch storage.State {
	case domainsystem.StorageMissing:
		return fmt.Sprintf("Na abertura do alerta, o DVR #%d não detectou discos e a recuperação automática foi bloqueada. Consulte a leitura atual em Monitoramento de dispositivos.", dvrID)
	case domainsystem.StorageUnavailable:
		return fmt.Sprintf("Na abertura do alerta, o DVR #%d estava sem armazenamento disponível e a recuperação automática foi bloqueada. Consulte a leitura atual em Monitoramento de dispositivos. Discos com falha ou em risco: %d de %d.", dvrID, storage.FailedDisks, storage.DiskCount)
	default:
		return fmt.Sprintf("O DVR #%d informou degradação do armazenamento. Discos com falha ou em risco: %d de %d.", dvrID, storage.FailedDisks, storage.DiskCount)
	}
}

// The caller has locked the current catalog binding and accepted the report
// timestamp. A disk observation in the unknown state contributes no disk evidence.
func (r *Repository) observeStorageAlerts(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, dvrUpdatedAt time.Time, storage domainsystem.DeviceStorage,
	channels []boundStorageChannel, at, now time.Time, changes *portssystem.StorageAlertChanges) error {
	evidence := make([]storageAlertEvidence, 0, 1+len(channels))
	if storage.State != domainsystem.StorageUnknown {
		evidence = append(evidence, storageAlertEvidence{
			resource:         storageAlertResource{kind: "dvr", id: dvrID},
			catalogUpdatedAt: dvrUpdatedAt, failing: storage.State != domainsystem.StorageHealthy,
			window: domainsystem.DiskConfirmationWindow, alertType: domainsystem.DvrStorageFailure,
			title:   "Falha no armazenamento do DVR",
			message: diskAlertMessage(dvrID, storage),
		})
	}
	for _, channel := range channels {
		if !channel.Recording && (!channel.Expected || !channel.recordingEnabled) {
			continue
		}
		updatedAt := dvrUpdatedAt
		if channel.cameraUpdatedAt.After(updatedAt) {
			updatedAt = channel.cameraUpdatedAt
		}
		evidence = append(evidence, storageAlertEvidence{
			resource:         storageAlertResource{kind: "camera", id: channel.cameraID, channel: channel.Channel},
			catalogUpdatedAt: updatedAt, failing: !channel.Recording,
			window: domainsystem.RecordingConfirmationWindow, alertType: domainsystem.CameraRecordingStopped,
			title:   "Gravação local da câmera interrompida",
			message: fmt.Sprintf("O canal %d do DVR #%d está com sinal e deveria estar gravando pela agenda contínua do equipamento. Duas leituras confirmaram a interrupção.", channel.Channel, dvrID),
		})
	}
	if len(evidence) == 0 {
		return nil
	}
	states, err := loadStorageAlertStates(ctx, tx, dvrID, evidence)
	if err != nil {
		return err
	}
	for _, sample := range evidence {
		state, exists := states[sample.resource]
		if err := r.applyStorageEvidence(ctx, tx, dvrID, sample, state, exists, at, now, changes); err != nil {
			return err
		}
	}
	return nil
}

func loadStorageAlertStates(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, evidence []storageAlertEvidence) (map[storageAlertResource]storageAlertState, error) {
	query := `
SELECT resource_type, resource_id, channel, pending_since, failing, COALESCE(active_alert_id, 0)
FROM system_storage_alert_state
WHERE dvr_id = ? AND (resource_type, resource_id, channel) IN ((?, ?, ?)` +
		strings.Repeat(", (?, ?, ?)", len(evidence)-1) + ")"
	args := make([]any, 0, 1+len(evidence)*3)
	args = append(args, dvrID)
	for _, sample := range evidence {
		args = append(args, sample.resource.kind, sample.resource.id, sample.resource.channel)
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make(map[storageAlertResource]storageAlertState)
	for rows.Next() {
		var resource storageAlertResource
		var state storageAlertState
		var pendingSince sql.NullTime
		if err := rows.Scan(&resource.kind, &resource.id, &resource.channel,
			&pendingSince, &state.pending.Failing, &state.alertID); err != nil {
			return nil, err
		}
		state.pending.Since = pendingSince.Time
		states[resource] = state
	}
	return states, rows.Err()
}

func (r *Repository) applyStorageEvidence(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, sample storageAlertEvidence,
	state storageAlertState, exists bool, at, now time.Time, changes *portssystem.StorageAlertChanges) error {
	if !sample.failing && state.alertID == 0 {
		if !exists {
			return nil
		}
		return deleteStorageAlertState(ctx, tx, dvrID, sample.resource)
	}
	if sample.failing && state.alertID != 0 {
		if state.pending.Since.IsZero() {
			return nil
		}
		// A failure invalidates pending recovery evidence. Preserve ownership
		// after manual closure until the device demonstrates recovery.
		return saveStorageAlertState(ctx, tx, dvrID, sample, domainsystem.StorageConfirmation{}, state.alertID)
	}
	if !state.pending.Since.Truncate(time.Second).After(sample.catalogUpdatedAt) {
		state.pending = domainsystem.StorageConfirmation{}
	}
	confirmed, changed := state.pending.Observe(at, sample.failing, sample.window)
	switch {
	case confirmed && sample.failing:
		// The locked catalog binding serializes insertions for this scope.
		// An old open incident on another binding is tracked by its own row.
		alert, err := insertOpenAlertTx(ctx, tx, domainsystem.AlertUpsertParams{
			AlertType: sample.alertType, Severity: domainsystem.AlertSeverityHigh, Title: sample.title,
			Message: sample.message, Source: "vms-engine", ResourceType: &sample.resource.kind, ResourceID: &sample.resource.id,
		})
		if err != nil {
			return err
		}
		if err := saveStorageAlertState(ctx, tx, dvrID, sample, domainsystem.StorageConfirmation{}, alert.ID); err != nil {
			return err
		}
		changes.Opened = append(changes.Opened, alert)
	case confirmed:
		if err := r.resolveStorageAlertTx(ctx, tx, sample, state.alertID, now, changes); err != nil {
			return err
		}
		return deleteStorageAlertState(ctx, tx, dvrID, sample.resource)
	case changed:
		return saveStorageAlertState(ctx, tx, dvrID, sample, state.pending, state.alertID)
	}
	return nil
}

func saveStorageAlertState(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, sample storageAlertEvidence,
	pending domainsystem.StorageConfirmation, alertID uint64) error {
	var cameraID, since, active any
	if sample.resource.kind == "camera" {
		cameraID = sample.resource.id
	}
	if !pending.Since.IsZero() {
		since = pending.Since
	}
	if alertID != 0 {
		active = alertID
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO system_storage_alert_state (resource_type, resource_id, dvr_id, camera_id, channel, pending_since, failing, active_alert_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE pending_since = VALUES(pending_since), failing = VALUES(failing), active_alert_id = VALUES(active_alert_id)`,
		sample.resource.kind, sample.resource.id, dvrID, cameraID, sample.resource.channel, since, pending.Failing, active)
	return err
}

func deleteStorageAlertState(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, resource storageAlertResource) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM system_storage_alert_state WHERE resource_type = ? AND resource_id = ? AND dvr_id = ? AND channel = ?",
		resource.kind, resource.id, dvrID, resource.channel)
	return err
}

func (r *Repository) resolveStorageAlertTx(ctx context.Context, tx *mysqldb.Tx, sample storageAlertEvidence,
	alertID uint64, now time.Time, changes *portssystem.StorageAlertChanges) error {
	result, err := tx.ExecContext(ctx, `
UPDATE system_alerts SET message = CONCAT(message, ' Normalização confirmada automaticamente.')
WHERE id = ? AND resource_type = ? AND resource_id = ? AND alert_type = ? AND source = 'vms-engine' AND resolved = 0`,
		alertID, sample.resource.kind, sample.resource.id, sample.alertType)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	alert, updated, err := r.resolveWithHistoryTx(ctx, tx, alertID, portssystem.ResolveAlertParams{ResolvedAt: now.UTC().Truncate(time.Second)})
	if updated {
		changes.Resolved = append(changes.Resolved, alert)
	}
	return err
}
