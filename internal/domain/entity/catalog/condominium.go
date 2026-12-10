package catalog

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type Condominium struct {
	ID        uint64
	Name      string `valid:"required,stringlength(1|100)"`
	Address   string `valid:"stringlength(0|255)"`
	Status    string `valid:"in(active|inactive)"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type NewCondominiumParams struct {
	Name    string
	Address string
	Status  string
}

func NewCondominium(p NewCondominiumParams) (Condominium, error) {
	c := Condominium{
		Name:    p.Name,
		Address: p.Address,
		Status:  p.Status,
	}
	c.Normalize()
	if err := c.Validate(); err != nil {
		return Condominium{}, err
	}
	return c, nil
}

func (c *Condominium) Normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Address = strings.TrimSpace(c.Address)
	c.Status = strings.ToLower(strings.TrimSpace(c.Status))

	if c.Status == "" {
		c.Status = "active"
	}
}

func (c Condominium) Validate() error {
	ok, err := govalidator.ValidateStruct(c)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type CondominiumUpdatePatch struct {
	Name    *string
	Address *string
	Status  *string
}

func (p *CondominiumUpdatePatch) Normalize() {
	if p.Name != nil {
		v := strings.TrimSpace(*p.Name)
		p.Name = &v
	}
	if p.Address != nil {
		v := strings.TrimSpace(*p.Address)
		p.Address = &v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
}

func (p CondominiumUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.Name != nil {
		type v struct {
			Name string `valid:"required,stringlength(1|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Name: *p.Name})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Address != nil {
		type v struct {
			Address string `valid:"stringlength(0|255)"`
		}
		ok, err := govalidator.ValidateStruct(v{Address: *p.Address})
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
