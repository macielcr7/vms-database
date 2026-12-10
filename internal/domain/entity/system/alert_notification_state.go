package system

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type AlertNotificationState struct {
	AlertID              uint64
	Channel              string
	LastNotifiedSeverity AlertSeverity
	LastNotifiedAt       time.Time
	NotificationCount    uint64
	RemoteResourceID     *string
	RemoteResourceURL    *string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type AlertNotificationStateUpsertParams struct {
	AlertID    uint64        `valid:"required"`
	Channel    string        `valid:"required,stringlength(1|50)"`
	Severity   AlertSeverity `valid:"required"`
	NotifiedAt time.Time
}

func NewAlertNotificationStateUpsertParams(p AlertNotificationStateUpsertParams) (AlertNotificationStateUpsertParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return AlertNotificationStateUpsertParams{}, err
	}
	return p, nil
}

func (p *AlertNotificationStateUpsertParams) Normalize() {
	p.Channel = strings.TrimSpace(p.Channel)
	p.NotifiedAt = p.NotifiedAt.UTC()
}

func (p AlertNotificationStateUpsertParams) Validate() error {
	fe := validation.FieldErrors{}
	ok, err := govalidator.ValidateStruct(p)
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if !p.Severity.IsValid() {
		fe["severity"] = "invalid"
	}
	if p.NotifiedAt.IsZero() {
		fe["notified_at"] = "required"
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}

type AlertNotificationStateRemoteResourceParams struct {
	AlertID           uint64 `valid:"required"`
	Channel           string `valid:"required,stringlength(1|50)"`
	RemoteResourceID  string `valid:"required,stringlength(1|100)"`
	RemoteResourceURL string `valid:"optional,stringlength(0|500)"`
}

func NewAlertNotificationStateRemoteResourceParams(p AlertNotificationStateRemoteResourceParams) (AlertNotificationStateRemoteResourceParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return AlertNotificationStateRemoteResourceParams{}, err
	}
	return p, nil
}

func (p *AlertNotificationStateRemoteResourceParams) Normalize() {
	p.Channel = strings.TrimSpace(p.Channel)
	p.RemoteResourceID = strings.TrimSpace(p.RemoteResourceID)
	p.RemoteResourceURL = strings.TrimSpace(p.RemoteResourceURL)
}

func (p AlertNotificationStateRemoteResourceParams) Validate() error {
	fe := validation.FieldErrors{}
	ok, err := govalidator.ValidateStruct(p)
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}
