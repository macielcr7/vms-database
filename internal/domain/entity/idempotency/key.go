package idempotency

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type Key struct {
	Scope        string
	Key          string
	RequestHash  string
	Status       string
	ResponseJSON []byte
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

type AcquireParams struct {
	Scope       string `valid:"required,stringlength(1|64)"`
	Key         string `valid:"required,stringlength(1|128)"`
	RequestHash string `valid:"stringlength(0|64)"`
	OwnerToken  string `valid:"required,stringlength(1|128)"`
	TTLSeconds  uint32
}

func NewAcquireParams(p AcquireParams) (AcquireParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return AcquireParams{}, err
	}
	return p, nil
}

func (p *AcquireParams) Normalize() {
	p.Scope = strings.TrimSpace(p.Scope)
	p.Key = strings.TrimSpace(p.Key)
	p.RequestHash = strings.TrimSpace(p.RequestHash)
	p.OwnerToken = strings.TrimSpace(p.OwnerToken)
	if p.TTLSeconds == 0 {
		p.TTLSeconds = 604800
	}
}

func (p AcquireParams) Validate() error {
	ok, err := govalidator.ValidateStruct(p)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type CompleteParams struct {
	Scope        string `valid:"required,stringlength(1|64)"`
	Key          string `valid:"required,stringlength(1|128)"`
	OwnerToken   string `valid:"required,stringlength(1|128)"`
	ResponseJSON any
}

func NewCompleteParams(p CompleteParams) (CompleteParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return CompleteParams{}, err
	}
	return p, nil
}

func (p *CompleteParams) Normalize() {
	p.Scope = strings.TrimSpace(p.Scope)
	p.Key = strings.TrimSpace(p.Key)
	p.OwnerToken = strings.TrimSpace(p.OwnerToken)
}

func (p CompleteParams) Validate() error {
	type completeValidation struct {
		Scope      string `valid:"required,stringlength(1|64)"`
		Key        string `valid:"required,stringlength(1|128)"`
		OwnerToken string `valid:"required,stringlength(1|128)"`
	}

	fe := validation.FieldErrors{}

	ok, err := govalidator.ValidateStruct(completeValidation{
		Scope:      p.Scope,
		Key:        p.Key,
		OwnerToken: p.OwnerToken,
	})
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}

	if p.ResponseJSON == nil {
		fe["response_json"] = "required"
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}

type FailParams struct {
	Scope        string `valid:"required,stringlength(1|64)"`
	Key          string `valid:"required,stringlength(1|128)"`
	OwnerToken   string `valid:"required,stringlength(1|128)"`
	ErrorMessage string
}

func NewFailParams(p FailParams) (FailParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return FailParams{}, err
	}
	return p, nil
}

func (p *FailParams) Normalize() {
	p.Scope = strings.TrimSpace(p.Scope)
	p.Key = strings.TrimSpace(p.Key)
	p.OwnerToken = strings.TrimSpace(p.OwnerToken)
	p.ErrorMessage = strings.TrimSpace(p.ErrorMessage)
}

func (p FailParams) Validate() error {
	ok, err := govalidator.ValidateStruct(p)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type ReleaseParams struct {
	Scope        string `valid:"required,stringlength(1|64)"`
	Key          string `valid:"required,stringlength(1|128)"`
	OwnerToken   string `valid:"required,stringlength(1|128)"`
	ErrorMessage string
}

func NewReleaseParams(p ReleaseParams) (ReleaseParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return ReleaseParams{}, err
	}
	return p, nil
}

func (p *ReleaseParams) Normalize() {
	p.Scope = strings.TrimSpace(p.Scope)
	p.Key = strings.TrimSpace(p.Key)
	p.OwnerToken = strings.TrimSpace(p.OwnerToken)
	p.ErrorMessage = strings.TrimSpace(p.ErrorMessage)
}

func (p ReleaseParams) Validate() error {
	ok, err := govalidator.ValidateStruct(p)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}
