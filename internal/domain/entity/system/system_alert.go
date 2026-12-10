package system

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type AlertSeverity string

const (
	AlertSeverityLow      AlertSeverity = "low"
	AlertSeverityMedium   AlertSeverity = "medium"
	AlertSeverityHigh     AlertSeverity = "high"
	AlertSeverityCritical AlertSeverity = "critical"
)

type Alert struct {
	ID             uint64
	AlertType      string
	Severity       AlertSeverity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Acknowledged   bool
	AcknowledgedBy *uint64
	AcknowledgedAt *time.Time
	Resolved       bool
	ResolvedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type AlertUpsertParams struct {
	AlertType    string        `valid:"required,stringlength(1|50)"`
	Severity     AlertSeverity `valid:"required"`
	Title        string        `valid:"required,stringlength(1|200)"`
	Message      string        `valid:"required"`
	Source       string        `valid:"required,stringlength(1|100)"`
	ResourceType *string
	ResourceID   *uint64
}

func NewAlertUpsertParams(p AlertUpsertParams) (AlertUpsertParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return AlertUpsertParams{}, err
	}
	return p, nil
}

func (p *AlertUpsertParams) Normalize() {
	p.AlertType = strings.TrimSpace(p.AlertType)
	p.Title = strings.TrimSpace(p.Title)
	p.Message = strings.TrimSpace(p.Message)
	p.Source = strings.TrimSpace(p.Source)
	if p.ResourceType != nil {
		value := strings.TrimSpace(*p.ResourceType)
		p.ResourceType = &value
	}
}

func (p AlertUpsertParams) Validate() error {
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
	if len(fe) > 0 {
		return fe
	}
	return nil
}

func (s AlertSeverity) IsValid() bool {
	switch s {
	case AlertSeverityLow, AlertSeverityMedium, AlertSeverityHigh, AlertSeverityCritical:
		return true
	default:
		return false
	}
}

func (s AlertSeverity) Rank() int {
	switch s {
	case AlertSeverityLow:
		return 1
	case AlertSeverityMedium:
		return 2
	case AlertSeverityHigh:
		return 3
	case AlertSeverityCritical:
		return 4
	default:
		return 0
	}
}

func (s AlertSeverity) LessThan(other AlertSeverity) bool {
	return s.Rank() < other.Rank()
}
