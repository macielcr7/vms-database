package media

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type LiveStreamSession struct {
	ID                  uint64
	CondominiumID       uint64
	DvrID               uint64
	CameraID            uint64
	UserID              uint64
	StreamID            string
	RequestedStreamType string
	EffectiveStreamType string
	StreamSwitchReason  string
	StreamSwitchedAt    time.Time
	ExpiresAt           time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type LiveStreamSessionCreateParams struct {
	DvrID     uint64 `valid:"required"`
	CameraID  uint64 `valid:"required"`
	UserID    uint64
	StreamID  string `valid:"stringlength(0|255)"`
	ExpiresAt time.Time
}

func NewLiveStreamSessionCreate(p LiveStreamSessionCreateParams) (LiveStreamSessionCreateParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return LiveStreamSessionCreateParams{}, err
	}
	return p, nil
}

func (p *LiveStreamSessionCreateParams) Normalize() {
	p.StreamID = strings.TrimSpace(p.StreamID)
	if !p.ExpiresAt.IsZero() {
		p.ExpiresAt = p.ExpiresAt.UTC()
	}
}

func (p LiveStreamSessionCreateParams) Validate() error {
	fe := validation.FieldErrors{}
	ok, err := govalidator.ValidateStruct(p)
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if p.ExpiresAt.IsZero() {
		fe["expires_at"] = "required"
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}

type LiveStreamSessionRenewParams struct {
	StreamID  *string
	ExpiresAt time.Time
}

func NewLiveStreamSessionRenew(p LiveStreamSessionRenewParams) (LiveStreamSessionRenewParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return LiveStreamSessionRenewParams{}, err
	}
	return p, nil
}

type LiveStreamSessionStreamStateParams struct {
	RequestedStreamType string
	EffectiveStreamType string
	Reason              string
	SwitchedAt          time.Time
}

func NewLiveStreamSessionStreamState(p LiveStreamSessionStreamStateParams) (LiveStreamSessionStreamStateParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return LiveStreamSessionStreamStateParams{}, err
	}
	return p, nil
}

func (p *LiveStreamSessionStreamStateParams) Normalize() {
	p.RequestedStreamType = strings.ToLower(strings.TrimSpace(p.RequestedStreamType))
	p.EffectiveStreamType = strings.ToLower(strings.TrimSpace(p.EffectiveStreamType))
	p.Reason = strings.TrimSpace(p.Reason)
	if !p.SwitchedAt.IsZero() {
		p.SwitchedAt = p.SwitchedAt.UTC()
	}
}

func (p LiveStreamSessionStreamStateParams) Validate() error {
	fe := validation.FieldErrors{}
	if !isLiveStreamType(p.RequestedStreamType) {
		fe["requested_stream_type"] = "must be one of main or sub"
	}
	if !isLiveStreamType(p.EffectiveStreamType) {
		fe["effective_stream_type"] = "must be one of main or sub"
	}
	type reasonValue struct {
		Reason string `valid:"stringlength(0|64)"`
	}
	ok, err := govalidator.ValidateStruct(reasonValue{Reason: p.Reason})
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if p.SwitchedAt.IsZero() {
		fe["stream_switched_at"] = "required"
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}

func isLiveStreamType(value string) bool {
	return value == "main" || value == "sub"
}

func (p *LiveStreamSessionRenewParams) Normalize() {
	if p.StreamID != nil {
		value := strings.TrimSpace(*p.StreamID)
		p.StreamID = &value
	}
	if !p.ExpiresAt.IsZero() {
		p.ExpiresAt = p.ExpiresAt.UTC()
	}
}

func (p LiveStreamSessionRenewParams) Validate() error {
	fe := validation.FieldErrors{}

	if p.ExpiresAt.IsZero() {
		fe["expires_at"] = "required"
	}
	if p.StreamID != nil {
		type streamValue struct {
			StreamID string `valid:"stringlength(0|255)"`
		}
		ok, err := govalidator.ValidateStruct(streamValue{StreamID: *p.StreamID})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
