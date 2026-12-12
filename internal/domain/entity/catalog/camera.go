package catalog

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type Camera struct {
	ID                      uint64
	DvrID                   uint64 `valid:"required"`
	DvrName                 string `valid:"-"`
	CondominiumID           uint64
	Channel                 int    `valid:"range(0|2147483647)"`
	Name                    string `valid:"required,stringlength(1|100)"`
	Description             string `valid:"stringlength(0|255)"`
	Model                   string `valid:"stringlength(0|100)"`
	StreamType              string `valid:"in(main|sub)"`
	Status                  string `valid:"in(active|inactive|error|offline)"`
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

type NewCameraParams struct {
	DvrID                   uint64
	Channel                 int
	Name                    string
	Description             string
	Model                   string
	StreamType              string
	Status                  string
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
}

func NewCamera(p NewCameraParams) (Camera, error) {
	c := Camera{
		DvrID:                   p.DvrID,
		Channel:                 p.Channel,
		Name:                    p.Name,
		Description:             p.Description,
		Model:                   p.Model,
		StreamType:              p.StreamType,
		Status:                  p.Status,
		RecordingEnabled:        p.RecordingEnabled,
		StreamingEnabled:        p.StreamingEnabled,
		ContinuousStreamEnabled: p.ContinuousStreamEnabled,
	}
	c.Normalize()
	if err := c.Validate(); err != nil {
		return Camera{}, err
	}
	return c, nil
}

func (c *Camera) Normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Description = strings.TrimSpace(c.Description)
	c.Model = strings.TrimSpace(c.Model)
	c.StreamType = strings.ToLower(strings.TrimSpace(c.StreamType))
	c.Status = strings.ToLower(strings.TrimSpace(c.Status))

	if c.StreamType == "" {
		c.StreamType = "main"
	}
	if c.Status == "" {
		c.Status = "active"
	}
}

func (c Camera) Validate() error {
	ok, err := govalidator.ValidateStruct(c)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type CameraUpdatePatch struct {
	DvrID                   *uint64
	Channel                 *int
	Name                    *string
	Description             *string
	Model                   *string
	StreamType              *string
	Status                  *string
	RecordingEnabled        *bool
	StreamingEnabled        *bool
	ContinuousStreamEnabled *bool
}

func (p *CameraUpdatePatch) Normalize() {
	if p.Name != nil {
		v := strings.TrimSpace(*p.Name)
		p.Name = &v
	}
	if p.Description != nil {
		v := strings.TrimSpace(*p.Description)
		p.Description = &v
	}
	if p.Model != nil {
		v := strings.TrimSpace(*p.Model)
		p.Model = &v
	}
	if p.StreamType != nil {
		v := strings.ToLower(strings.TrimSpace(*p.StreamType))
		p.StreamType = &v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
}

func (p CameraUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.DvrID != nil {
		type v struct {
			DvrID uint64 `valid:"required"`
		}
		ok, err := govalidator.ValidateStruct(v{DvrID: *p.DvrID})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Channel != nil {
		type v struct {
			Channel int `valid:"range(0|2147483647)"`
		}
		ok, err := govalidator.ValidateStruct(v{Channel: *p.Channel})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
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
	if p.Model != nil {
		type v struct {
			Model string `valid:"stringlength(0|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Model: *p.Model})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.StreamType != nil {
		type v struct {
			StreamType string `valid:"required,in(main|sub)"`
		}
		ok, err := govalidator.ValidateStruct(v{StreamType: *p.StreamType})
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

	if len(fe) > 0 {
		return fe
	}
	return nil
}
