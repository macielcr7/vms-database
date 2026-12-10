package iam

import (
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type RolePermission struct {
	ID           uint64
	RoleID       uint64
	PermissionID uint64
	GrantedBy    uint64
	CreatedAt    time.Time
}

type NewRolePermissionParams struct {
	RoleID       uint64
	PermissionID uint64
	GrantedBy    uint64
}

func NewRolePermission(p NewRolePermissionParams) (RolePermission, error) {
	rp := RolePermission{
		RoleID:       p.RoleID,
		PermissionID: p.PermissionID,
		GrantedBy:    p.GrantedBy,
	}
	if err := rp.Validate(); err != nil {
		return RolePermission{}, err
	}
	return rp, nil
}

func (rp RolePermission) Validate() error {
	type rolePermValidation struct {
		RoleID       uint64 `valid:"required"`
		PermissionID uint64 `valid:"required"`
	}
	v := rolePermValidation{RoleID: rp.RoleID, PermissionID: rp.PermissionID}

	ok, err := govalidator.ValidateStruct(v)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type RolePermissionUpdatePatch struct {
	RoleID       *uint64
	PermissionID *uint64
	GrantedBy    *uint64
}

func (p RolePermissionUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.RoleID != nil {
		type v struct {
			RoleID uint64 `valid:"required"`
		}
		ok, err := govalidator.ValidateStruct(v{RoleID: *p.RoleID})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.PermissionID != nil {
		type v struct {
			PermissionID uint64 `valid:"required"`
		}
		ok, err := govalidator.ValidateStruct(v{PermissionID: *p.PermissionID})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.GrantedBy != nil {
		type v struct {
			GrantedBy uint64 `valid:"required"`
		}
		ok, err := govalidator.ValidateStruct(v{GrantedBy: *p.GrantedBy})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
