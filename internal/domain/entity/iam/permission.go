package iam

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type Permission struct {
	ID          uint64
	Permission  string
	Description string
	Status      EntityStatus
	CreatedAt   time.Time
}

type NewPermissionParams struct {
	Permission  string
	Description string
	Status      string
}

func NewPermission(p NewPermissionParams) (Permission, error) {
	perm := Permission{
		Permission:  p.Permission,
		Description: p.Description,
		Status:      EntityStatus(p.Status),
	}
	perm.Normalize()
	if err := perm.Validate(); err != nil {
		return Permission{}, err
	}
	return perm, nil
}

func (p *Permission) Normalize() {
	p.Permission = strings.TrimSpace(p.Permission)
	p.Description = strings.TrimSpace(p.Description)
	p.Status = EntityStatus(strings.ToLower(strings.TrimSpace(string(p.Status))))
	if p.Status == "" {
		p.Status = EntityStatusActive
	}
}

func (p Permission) Validate() error {
	type permValidation struct {
		Permission  string `valid:"required,stringlength(1|100)"`
		Description string `valid:"stringlength(0|255)"`
		Status      string `valid:"in(active|inactive)"`
	}
	v := permValidation{Permission: p.Permission, Description: p.Description, Status: string(p.Status)}

	ok, err := govalidator.ValidateStruct(v)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type PermissionUpdatePatch struct {
	Permission  *string
	Description *string
	Status      *string
}

func (p *PermissionUpdatePatch) Normalize() {
	if p.Permission != nil {
		v := strings.TrimSpace(*p.Permission)
		p.Permission = &v
	}
	if p.Description != nil {
		v := strings.TrimSpace(*p.Description)
		p.Description = &v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
}

func (p PermissionUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.Permission != nil {
		type v struct {
			Permission string `valid:"required,stringlength(1|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Permission: *p.Permission})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Description != nil {
		type v struct {
			Description string `valid:"stringlength(0|255)"`
		}
		ok, err := govalidator.ValidateStruct(v{Description: *p.Description})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Status != nil {
		type v struct {
			Status string `valid:"required,in(active|inactive)"`
		}
		ok, err := govalidator.ValidateStruct(v{Status: *p.Status})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
