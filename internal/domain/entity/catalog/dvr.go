package catalog

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type Dvr struct {
	ID              uint64
	Name            string `valid:"required,stringlength(1|100)"`
	Description     string `valid:"stringlength(0|255)"`
	CondominiumID   uint64
	CondominiumName string `valid:"-"`
	IPAddress       string `valid:"required,ip,stringlength(1|45)"`
	Port            int    `valid:"range(1|65535)"`
	Username        string `valid:"required,stringlength(1|50)"`
	Password        string `valid:"stringlength(0|100)"`
	Manufacturer    string `valid:"required,stringlength(1|50)"`
	Model           string `valid:"stringlength(0|100)"`
	FirmwareVersion string `valid:"stringlength(0|50)"`
	SerialNumber    string `valid:"stringlength(0|100)"`
	Status          string `valid:"in(active|inactive|error|offline)"`
	MaxChannels     int    `valid:"range(1|2147483647)"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type NewDvrParams struct {
	Name            string
	Description     string
	CondominiumID   uint64
	IPAddress       string
	Port            int
	Username        string
	Password        string
	Manufacturer    string
	Model           string
	FirmwareVersion string
	SerialNumber    string
	Status          string
	MaxChannels     int
}

func NewDvr(p NewDvrParams) (Dvr, error) {
	d := Dvr{
		Name:            p.Name,
		Description:     p.Description,
		CondominiumID:   p.CondominiumID,
		IPAddress:       p.IPAddress,
		Port:            p.Port,
		Username:        p.Username,
		Password:        p.Password,
		Manufacturer:    p.Manufacturer,
		Model:           p.Model,
		FirmwareVersion: p.FirmwareVersion,
		SerialNumber:    p.SerialNumber,
		Status:          p.Status,
		MaxChannels:     p.MaxChannels,
	}
	d.Normalize()
	if err := d.Validate(); err != nil {
		return Dvr{}, err
	}
	return d, nil
}

func (d *Dvr) Normalize() {
	d.Name = strings.TrimSpace(d.Name)
	d.Description = strings.TrimSpace(d.Description)
	d.IPAddress = strings.TrimSpace(d.IPAddress)
	d.Username = strings.TrimSpace(d.Username)
	d.Password = strings.TrimSpace(d.Password)
	d.Manufacturer = NormalizeDvrManufacturer(d.Manufacturer)
	d.Model = strings.TrimSpace(d.Model)
	d.FirmwareVersion = strings.TrimSpace(d.FirmwareVersion)
	d.SerialNumber = strings.TrimSpace(d.SerialNumber)
	d.Status = strings.ToLower(strings.TrimSpace(d.Status))

	if d.Port == 0 {
		d.Port = 37777
	}
	if d.MaxChannels == 0 {
		d.MaxChannels = 32
	}
	if d.Status == "" {
		d.Status = "active"
	}
}

func (d Dvr) Validate() error {
	ok, err := govalidator.ValidateStruct(d)
	if !ok || err != nil {
		return validation.ToFieldErrors(err)
	}
	if !IsSupportedDvrManufacturer(d.Manufacturer) {
		return validation.FieldErrors{"manufacturer": "in"}
	}
	return nil
}

type DvrUpdatePatch struct {
	Name            *string
	Description     *string
	CondominiumID   *uint64
	IPAddress       *string
	Port            *int
	Username        *string
	Password        *string
	Manufacturer    *string
	Model           *string
	FirmwareVersion *string
	SerialNumber    *string
	Status          *string
	MaxChannels     *int
}

func (p *DvrUpdatePatch) Normalize() {
	if p.Name != nil {
		v := strings.TrimSpace(*p.Name)
		p.Name = &v
	}
	if p.Description != nil {
		v := strings.TrimSpace(*p.Description)
		p.Description = &v
	}
	if p.IPAddress != nil {
		v := strings.TrimSpace(*p.IPAddress)
		p.IPAddress = &v
	}
	if p.Username != nil {
		v := strings.TrimSpace(*p.Username)
		p.Username = &v
	}
	if p.Password != nil {
		v := strings.TrimSpace(*p.Password)
		p.Password = &v
	}
	if p.Manufacturer != nil {
		v := NormalizeDvrManufacturer(*p.Manufacturer)
		p.Manufacturer = &v
	}
	if p.Model != nil {
		v := strings.TrimSpace(*p.Model)
		p.Model = &v
	}
	if p.FirmwareVersion != nil {
		v := strings.TrimSpace(*p.FirmwareVersion)
		p.FirmwareVersion = &v
	}
	if p.SerialNumber != nil {
		v := strings.TrimSpace(*p.SerialNumber)
		p.SerialNumber = &v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
}

func (p DvrUpdatePatch) Validate() error {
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
	if p.Description != nil {
		type v struct {
			Description string `valid:"stringlength(0|255)"`
		}
		ok, err := govalidator.ValidateStruct(v{Description: *p.Description})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.IPAddress != nil {
		type v struct {
			IPAddress string `valid:"required,ip,stringlength(1|45)"`
		}
		ok, err := govalidator.ValidateStruct(v{IPAddress: *p.IPAddress})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Port != nil {
		type v struct {
			Port int `valid:"required,range(1|65535)"`
		}
		ok, err := govalidator.ValidateStruct(v{Port: *p.Port})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Username != nil {
		type v struct {
			Username string `valid:"required,stringlength(1|50)"`
		}
		ok, err := govalidator.ValidateStruct(v{Username: *p.Username})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Password != nil {
		type v struct {
			Password string `valid:"stringlength(0|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Password: *p.Password})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Manufacturer != nil {
		type v struct {
			Manufacturer string `valid:"required,stringlength(1|50)"`
		}
		ok, err := govalidator.ValidateStruct(v{Manufacturer: *p.Manufacturer})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		} else if !IsSupportedDvrManufacturer(*p.Manufacturer) {
			fe["manufacturer"] = "in"
		}
	}
	if p.Model != nil {
		type v struct {
			Model string `valid:"stringlength(0|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Model: *p.Model})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.FirmwareVersion != nil {
		type v struct {
			FirmwareVersion string `valid:"stringlength(0|50)"`
		}
		ok, err := govalidator.ValidateStruct(v{FirmwareVersion: *p.FirmwareVersion})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.SerialNumber != nil {
		type v struct {
			SerialNumber string `valid:"stringlength(0|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{SerialNumber: *p.SerialNumber})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Status != nil {
		type v struct {
			Status string `valid:"required,in(active|inactive|error|offline)"`
		}
		ok, err := govalidator.ValidateStruct(v{Status: *p.Status})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.CondominiumID != nil && *p.CondominiumID == 0 {
		fe["condominium_id"] = "required"
	}
	if p.MaxChannels != nil {
		type v struct {
			MaxChannels int `valid:"required,range(1|2147483647)"`
		}
		ok, err := govalidator.ValidateStruct(v{MaxChannels: *p.MaxChannels})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
