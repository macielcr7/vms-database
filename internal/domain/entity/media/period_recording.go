package media

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type PeriodRecording struct {
	ID              uint64
	CondominiumID   uint64
	DvrID           uint64
	CameraID        uint64
	UserID          uint64
	StartTime       time.Time
	EndTime         time.Time
	ReleaseAt       time.Time
	Status          string
	StatusMessage   string
	ReplaySessionID uint64
	MediaState      MediaState
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type PeriodRecordingCreateParams struct {
	DvrID     uint64 `valid:"required"`
	CameraID  uint64 `valid:"required"`
	UserID    uint64
	StartTime time.Time
	EndTime   time.Time
	ReleaseAt time.Time
}

func NewPeriodRecordingCreate(p PeriodRecordingCreateParams) (PeriodRecordingCreateParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return PeriodRecordingCreateParams{}, err
	}
	return p, nil
}

func (p *PeriodRecordingCreateParams) Normalize() {
	if !p.StartTime.IsZero() {
		p.StartTime = p.StartTime.UTC()
	}
	if !p.EndTime.IsZero() {
		p.EndTime = p.EndTime.UTC()
	}
	if !p.ReleaseAt.IsZero() {
		p.ReleaseAt = p.ReleaseAt.UTC()
	}
}

func (p PeriodRecordingCreateParams) Validate() error {
	fe := validation.FieldErrors{}

	ok, err := govalidator.ValidateStruct(struct {
		DvrID    uint64 `valid:"required"`
		CameraID uint64 `valid:"required"`
	}{
		DvrID:    p.DvrID,
		CameraID: p.CameraID,
	})
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}

	if p.StartTime.IsZero() {
		fe["start_time"] = "required"
	}
	if p.EndTime.IsZero() {
		fe["end_time"] = "required"
	}
	if p.ReleaseAt.IsZero() {
		fe["release_at"] = "required"
	}
	if !p.StartTime.IsZero() && !p.EndTime.IsZero() && !p.EndTime.After(p.StartTime) {
		fe["end_time"] = "must_be_after_start_time"
	}
	if !p.EndTime.IsZero() && !p.ReleaseAt.IsZero() && p.ReleaseAt.Before(p.EndTime) {
		fe["release_at"] = "must_be_on_or_after_end_time"
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}

type PeriodRecordingUpdateStatusPatch struct {
	Status          *string
	StatusMessage   *string
	ReplaySessionID *uint64
}

func (p *PeriodRecordingUpdateStatusPatch) Normalize() {
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
	if p.StatusMessage != nil {
		v := strings.TrimSpace(*p.StatusMessage)
		p.StatusMessage = &v
	}
}

func (p PeriodRecordingUpdateStatusPatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.Status != nil {
		type v struct {
			Status string `valid:"required,in(pending|scheduled|processing|completed|failed|canceled)"`
		}
		ok, err := govalidator.ValidateStruct(v{Status: *p.Status})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.StatusMessage != nil {
		type v struct {
			StatusMessage string `valid:"stringlength(0|500)"`
		}
		ok, err := govalidator.ValidateStruct(v{StatusMessage: *p.StatusMessage})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
