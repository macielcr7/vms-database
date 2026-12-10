package iam

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type Role struct {
	ID          uint64
	Name        string
	Description string
	Status      EntityStatus
	DelegatedAssignable bool
	CreatedAt   time.Time
}

type NewRoleParams struct {
	Name        string
	Description string
	Status      string
	DelegatedAssignable bool
}

func NewRole(p NewRoleParams) (Role, error) {
	r := Role{
		Name:                p.Name,
		Description:         p.Description,
		Status:              EntityStatus(p.Status),
		DelegatedAssignable: p.DelegatedAssignable,
	}
	r.Normalize()
	if err := r.Validate(); err != nil {
		return Role{}, err
	}
	return r, nil
}

func (r *Role) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Description = strings.TrimSpace(r.Description)
	r.Status = EntityStatus(strings.ToLower(strings.TrimSpace(string(r.Status))))
	if r.Status == "" {
		r.Status = EntityStatusActive
	}
}

func (r Role) Validate() error {
	type roleValidation struct {
		Name        string `valid:"required,stringlength(1|50)"`
		Description string `valid:"stringlength(0|255)"`
		Status      string `valid:"in(active|inactive)"`
	}
	v := roleValidation{Name: r.Name, Description: r.Description, Status: string(r.Status)}

	ok, err := govalidator.ValidateStruct(v)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type RoleUpdatePatch struct {
	Name        *string
	Description *string
	Status      *string
	DelegatedAssignable *bool
}

func (p *RoleUpdatePatch) Normalize() {
	if p.Name != nil {
		v := strings.TrimSpace(*p.Name)
		p.Name = &v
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

func (p RoleUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.Name != nil {
		type v struct {
			Name string `valid:"required,stringlength(1|50)"`
		}
		ok, err := govalidator.ValidateStruct(v{Name: *p.Name})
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
