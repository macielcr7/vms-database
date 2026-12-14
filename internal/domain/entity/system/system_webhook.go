package system

import (
	"net/url"
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type WebhookEndpointStatus string

const (
	WebhookEndpointStatusActive   WebhookEndpointStatus = "active"
	WebhookEndpointStatusInactive WebhookEndpointStatus = "inactive"
)

type WebhookDeliveryScope string

const (
	WebhookDeliveryScopeManaged     WebhookDeliveryScope = "managed"
	WebhookDeliveryScopeEnvironment WebhookDeliveryScope = "environment"
)

type WebhookDeliveryStatus string

const (
	WebhookDeliveryStatusSuccess WebhookDeliveryStatus = "success"
	WebhookDeliveryStatusFailed  WebhookDeliveryStatus = "failed"
)

const (
	WebhookAlertOpened       = "system_alert.opened"
	WebhookAlertEscalated    = "system_alert.escalated"
	WebhookAlertAcknowledged = "system_alert.acknowledged"
	WebhookAlertResolved     = "system_alert.resolved"
)

func IsAlertWebhookEvent(event string) bool {
	switch event {
	case WebhookAlertOpened, WebhookAlertEscalated, WebhookAlertAcknowledged, WebhookAlertResolved:
		return true
	default:
		return false
	}
}

type WebhookEndpoint struct {
	ID                      uint64
	Name                    string
	Description             *string
	URL                     string
	Status                  WebhookEndpointStatus
	MinSeverity             AlertSeverity
	TimeoutSeconds          uint32
	RetryMaxAttempts        uint32
	RetryBackoffSeconds     uint32
	HasBearerToken          bool
	HasSecret               bool
	LastDeliveryStatus      *WebhookDeliveryStatus
	LastDeliveryAttemptedAt *time.Time
	LastErrorMessage        *string
	SuccessCount24h         uint32
	FailedCount24h          uint32
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

type WebhookDelivery struct {
	ID                  uint64
	EndpointID          *uint64
	EndpointName        string
	EndpointURL         string
	EndpointScope       WebhookDeliveryScope
	AlertID             uint64
	WebhookEvent        string
	Status              WebhookDeliveryStatus
	HTTPStatus          *uint32
	DurationMs          uint32
	ErrorMessage        *string
	RetryOfDeliveryID   *uint64
	AttemptNumber       uint32
	MaxAttempts         uint32
	RetryBackoffSeconds uint32
	NextAttemptAt       *time.Time
	RetryClaimedAt      *time.Time
	PayloadJSON         *string
	AttemptedAt         time.Time
	CreatedAt           time.Time
}

type WebhookDispatchTarget struct {
	EndpointID          uint64
	Name                string
	URL                 string
	Scope               WebhookDeliveryScope
	MinSeverity         AlertSeverity
	TimeoutSeconds      uint32
	RetryMaxAttempts    uint32
	RetryBackoffSeconds uint32
	BearerToken         *string
	Secret              *string
}

type WebhookEndpointParams struct {
	Name                string                `valid:"required,stringlength(1|120)"`
	Description         *string               `valid:"-"`
	URL                 string                `valid:"required,stringlength(1|2048)"`
	Status              WebhookEndpointStatus `valid:"required"`
	MinSeverity         AlertSeverity         `valid:"required"`
	TimeoutSeconds      uint32                `valid:"required"`
	RetryMaxAttempts    uint32                `valid:"-"`
	RetryBackoffSeconds uint32                `valid:"-"`
	BearerToken         *string               `valid:"-"`
	Secret              *string               `valid:"-"`
}

func NewWebhookEndpointParams(p WebhookEndpointParams) (WebhookEndpointParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return WebhookEndpointParams{}, err
	}
	return p, nil
}

func (p *WebhookEndpointParams) Normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.URL = strings.TrimSpace(p.URL)
	if p.RetryBackoffSeconds == 0 {
		p.RetryBackoffSeconds = 5
	}
	if p.Description != nil {
		value := strings.TrimSpace(*p.Description)
		if value == "" {
			p.Description = nil
		} else {
			p.Description = &value
		}
	}
	if p.BearerToken != nil {
		value := strings.TrimSpace(*p.BearerToken)
		if value == "" {
			p.BearerToken = nil
		} else {
			p.BearerToken = &value
		}
	}
	if p.Secret != nil {
		value := strings.TrimSpace(*p.Secret)
		if value == "" {
			p.Secret = nil
		} else {
			p.Secret = &value
		}
	}
}

func (p WebhookEndpointParams) Validate() error {
	fe := validation.FieldErrors{}
	ok, err := govalidator.ValidateStruct(struct {
		Name string `valid:"required,stringlength(1|120)"`
		URL  string `valid:"required,stringlength(1|2048)"`
	}{Name: p.Name, URL: p.URL})
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}
	if !p.Status.IsValid() {
		fe["status"] = "invalid"
	}
	if !p.MinSeverity.IsValid() {
		fe["min_severity"] = "invalid"
	}
	if p.TimeoutSeconds == 0 || p.TimeoutSeconds > 30 {
		fe["timeout_seconds"] = "must be between 1 and 30"
	}
	if p.RetryMaxAttempts > 5 {
		fe["retry_max_attempts"] = "must be between 0 and 5"
	}
	if p.RetryBackoffSeconds == 0 || p.RetryBackoffSeconds > 300 {
		fe["retry_backoff_seconds"] = "must be between 1 and 300"
	}
	parsed, parseErr := url.ParseRequestURI(p.URL)
	if parseErr != nil || parsed.Scheme == "" || parsed.Host == "" {
		fe["url"] = "invalid"
	}
	if len(fe) > 0 {
		return fe
	}
	return nil
}

func (s WebhookEndpointStatus) IsValid() bool {
	switch s {
	case WebhookEndpointStatusActive, WebhookEndpointStatusInactive:
		return true
	default:
		return false
	}
}

func (s WebhookDeliveryScope) IsValid() bool {
	switch s {
	case WebhookDeliveryScopeManaged, WebhookDeliveryScopeEnvironment:
		return true
	default:
		return false
	}
}

func (s WebhookDeliveryStatus) IsValid() bool {
	switch s {
	case WebhookDeliveryStatusSuccess, WebhookDeliveryStatusFailed:
		return true
	default:
		return false
	}
}
