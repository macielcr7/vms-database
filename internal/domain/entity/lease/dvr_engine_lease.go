package lease

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

const (
	DefaultTTLSeconds  uint32 = 60
	MinTTLSeconds      uint32 = 15
	MaxTTLSeconds      uint32 = 300
	maxInstanceIDBytes        = 64
)

type DvrEngineLease struct {
	DvrID           uint64
	OwnerEngineID   string
	OwnerInstanceID string
	OwnerAddr       string
	LeaseExpiresAt  time.Time
	FencingToken    uint64
	LastRenewedAt   time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	ObservedAt      time.Time
}

type AcquireOrRenewParams struct {
	DvrID                uint64 `valid:"required"`
	EngineID             string `valid:"required,stringlength(1|128)"`
	InstanceID           string
	OwnerAddr            string `valid:"required,stringlength(1|255)"`
	TTLSeconds           uint32
	ExpectedFencingToken *uint64
}

func NewAcquireOrRenewParams(p AcquireOrRenewParams) (AcquireOrRenewParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return AcquireOrRenewParams{}, err
	}
	return p, nil
}

func (p *AcquireOrRenewParams) Normalize() {
	p.EngineID = strings.TrimSpace(p.EngineID)
	p.InstanceID = strings.TrimSpace(p.InstanceID)
	p.OwnerAddr = strings.TrimSpace(p.OwnerAddr)

	switch {
	case p.TTLSeconds == 0:
		p.TTLSeconds = DefaultTTLSeconds
	case p.TTLSeconds < MinTTLSeconds:
		p.TTLSeconds = MinTTLSeconds
	case p.TTLSeconds > MaxTTLSeconds:
		p.TTLSeconds = MaxTTLSeconds
	}
}

func (p AcquireOrRenewParams) Validate() error {
	type acquireValidation struct {
		DvrID     uint64 `valid:"required"`
		EngineID  string `valid:"required,stringlength(1|128)"`
		OwnerAddr string `valid:"required,stringlength(1|255)"`
	}

	fe := validation.FieldErrors{}

	ok, err := govalidator.ValidateStruct(acquireValidation{
		DvrID:     p.DvrID,
		EngineID:  p.EngineID,
		OwnerAddr: p.OwnerAddr,
	})
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if len(p.InstanceID) > maxInstanceIDBytes {
		fe["instance_id"] = "must be at most 64 bytes"
	}
	if p.TTLSeconds < MinTTLSeconds || p.TTLSeconds > MaxTTLSeconds {
		fe["ttl_seconds"] = "must be between 15 and 300"
	}
	if p.ExpectedFencingToken != nil && *p.ExpectedFencingToken == 0 {
		fe["expected_fencing_token"] = "must be greater than 0"
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}

type ReleaseParams struct {
	DvrID        uint64 `valid:"required"`
	EngineID     string `valid:"required,stringlength(1|128)"`
	InstanceID   string
	FencingToken uint64 `valid:"required"`
}

func NewReleaseParams(p ReleaseParams) (ReleaseParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return ReleaseParams{}, err
	}
	return p, nil
}

func (p *ReleaseParams) Normalize() {
	p.EngineID = strings.TrimSpace(p.EngineID)
	p.InstanceID = strings.TrimSpace(p.InstanceID)
}

func (p ReleaseParams) Validate() error {
	type releaseValidation struct {
		DvrID        uint64 `valid:"required"`
		EngineID     string `valid:"required,stringlength(1|128)"`
		FencingToken uint64 `valid:"required"`
	}

	ok, err := govalidator.ValidateStruct(releaseValidation{
		DvrID:        p.DvrID,
		EngineID:     p.EngineID,
		FencingToken: p.FencingToken,
	})
	fe := validation.FieldErrors{}
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if len(p.InstanceID) > maxInstanceIDBytes {
		fe["instance_id"] = "must be at most 64 bytes"
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}
