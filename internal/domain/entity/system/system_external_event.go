package system

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type ExternalEvent struct {
	ID             uint64
	AlertID        uint64
	EventType      string
	Severity       AlertSeverity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Deduplicated   bool
	CorrelationID  *string
	RequestID      *string
	IdempotencyKey *string
	SourceService  *string
	RawPayloadJSON string
	CreatedAt      time.Time
}

type ExternalEventCreateParams struct {
	AlertID        uint64        `valid:"required"`
	EventType      string        `valid:"required,stringlength(1|100)"`
	Severity       AlertSeverity `valid:"required"`
	Title          string        `valid:"required,stringlength(1|255)"`
	Message        string        `valid:"required,stringlength(1|2000)"`
	Source         string        `valid:"required,stringlength(1|255)"`
	ResourceType   *string
	ResourceID     *uint64
	Deduplicated   bool
	CorrelationID  *string `valid:"-"`
	RequestID      *string `valid:"-"`
	IdempotencyKey *string `valid:"-"`
	SourceService  *string `valid:"-"`
	RawPayloadJSON string  `valid:"required,stringlength(1|10000)"`
}

func NewExternalEventCreateParams(p ExternalEventCreateParams) (ExternalEventCreateParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return ExternalEventCreateParams{}, err
	}
	return p, nil
}

func (p *ExternalEventCreateParams) Normalize() {
	p.EventType = strings.TrimSpace(p.EventType)
	p.Title = strings.TrimSpace(p.Title)
	p.Message = strings.TrimSpace(p.Message)
	p.Source = strings.TrimSpace(p.Source)
	p.RawPayloadJSON = strings.TrimSpace(p.RawPayloadJSON)
	if p.ResourceType != nil {
		value := strings.TrimSpace(*p.ResourceType)
		if value == "" {
			p.ResourceType = nil
		} else {
			p.ResourceType = &value
		}
	}
	if p.CorrelationID != nil {
		value := strings.TrimSpace(*p.CorrelationID)
		if value == "" {
			p.CorrelationID = nil
		} else {
			p.CorrelationID = &value
		}
	}
	if p.RequestID != nil {
		value := strings.TrimSpace(*p.RequestID)
		if value == "" {
			p.RequestID = nil
		} else {
			p.RequestID = &value
		}
	}
	if p.IdempotencyKey != nil {
		value := strings.TrimSpace(*p.IdempotencyKey)
		if value == "" {
			p.IdempotencyKey = nil
		} else {
			p.IdempotencyKey = &value
		}
	}
	if p.SourceService != nil {
		value := strings.TrimSpace(*p.SourceService)
		if value == "" {
			p.SourceService = nil
		} else {
			p.SourceService = &value
		}
	}
}

func (p ExternalEventCreateParams) Validate() error {
	fe := validation.FieldErrors{}
	ok, err := govalidator.ValidateStruct(p)
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if !p.Severity.IsValid() {
		fe["severity"] = "invalid"
	}
	if (p.ResourceType == nil) != (p.ResourceID == nil) {
		fe["resource"] = "resource_type and resource_id must be set together"
	}
	if p.ResourceType != nil {
		type resourceTypeCheck struct {
			ResourceType string `valid:"required,stringlength(1|50)"`
		}
		ok, err := govalidator.ValidateStruct(resourceTypeCheck{ResourceType: *p.ResourceType})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if !govalidator.IsJSON(p.RawPayloadJSON) {
		fe["raw_payload_json"] = "invalid"
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}
