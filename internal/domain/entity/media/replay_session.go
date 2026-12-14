package media

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type ReplaySession struct {
	ID                   uint64
	CondominiumID        uint64
	DvrID                uint64
	CameraID             uint64
	UserID               uint64
	StartTime            time.Time
	EndTime              time.Time
	Status               string
	FileName             string
	FilePath             string
	SourceFrameRate      string
	FileSize             uint64
	ConversionStatus     string
	ConversionGeneration uint64
	CaptureGeneration    uint64
	ConversionStartedAt  time.Time
	Mp4FileName          string
	Mp4FilePath          string
	Mp4FileSize          uint64
	Mp4DurationSeconds   float32
	OriginalDeleted      bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type ReplaySessionCreateParams struct {
	DvrID     uint64 `valid:"required"`
	CameraID  uint64 `valid:"required"`
	UserID    uint64
	StartTime time.Time
	EndTime   time.Time
	FileName  string `valid:"stringlength(0|50)"`
	FilePath  string `valid:"stringlength(0|500)"`
}

func NewReplaySessionCreate(p ReplaySessionCreateParams) (ReplaySessionCreateParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return ReplaySessionCreateParams{}, err
	}
	return p, nil
}

func (p *ReplaySessionCreateParams) Normalize() {
	p.FileName = strings.TrimSpace(p.FileName)
	p.FilePath = strings.TrimSpace(p.FilePath)
}

func (p ReplaySessionCreateParams) Validate() error {
	ok, err := govalidator.ValidateStruct(p)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type ReplaySessionUpdatePatch struct {
	FileSize                     *uint64
	SourceFrameRate              *string
	Status                       *string
	ConversionStatus             *string
	ExpectedConversionStatus     *string
	ExpectedConversionGeneration *uint64
	Mp4FileName                  *string
	Mp4FilePath                  *string
	Mp4FileSize                  *uint64
	Mp4DurationSeconds           *float32
	ConversionStartedAt          *time.Time
	ExpectedConversionStartedAt  *time.Time
	ConversionCompletedAt        *time.Time
	ConversionError              *string
	OriginalDeleted              *bool
}

func (p *ReplaySessionUpdatePatch) Normalize() {
	if p.SourceFrameRate != nil {
		v := strings.TrimSpace(*p.SourceFrameRate)
		p.SourceFrameRate = &v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}
	if p.ConversionStatus != nil {
		v := strings.ToLower(strings.TrimSpace(*p.ConversionStatus))
		p.ConversionStatus = &v
	}
	if p.ExpectedConversionStatus != nil {
		v := strings.ToLower(strings.TrimSpace(*p.ExpectedConversionStatus))
		p.ExpectedConversionStatus = &v
	}
	if p.Mp4FileName != nil {
		v := strings.TrimSpace(*p.Mp4FileName)
		p.Mp4FileName = &v
	}
	if p.Mp4FilePath != nil {
		v := strings.TrimSpace(*p.Mp4FilePath)
		p.Mp4FilePath = &v
	}
	if p.ConversionError != nil {
		v := strings.TrimSpace(*p.ConversionError)
		p.ConversionError = &v
	}
	if p.ConversionStartedAt != nil {
		v := p.ConversionStartedAt.UTC()
		p.ConversionStartedAt = &v
	}
	if p.ExpectedConversionStartedAt != nil {
		v := p.ExpectedConversionStartedAt.UTC()
		p.ExpectedConversionStartedAt = &v
	}
	if p.ConversionCompletedAt != nil {
		v := p.ConversionCompletedAt.UTC()
		p.ConversionCompletedAt = &v
	}
}

func (p ReplaySessionUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.SourceFrameRate != nil && len(*p.SourceFrameRate) > 64 {
		fe["source_frame_rate"] = "invalid"
	}
	if p.Status != nil {
		type v struct {
			Status string `valid:"required,in(pending|downloading|completed|failed)"`
		}
		ok, err := govalidator.ValidateStruct(v{Status: *p.Status})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.ConversionStatus != nil {
		type v struct {
			ConversionStatus string `valid:"required,in(pending|queued|converting|completed|failed|skipped)"`
		}
		ok, err := govalidator.ValidateStruct(v{ConversionStatus: *p.ConversionStatus})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.ExpectedConversionStatus != nil {
		type v struct {
			ExpectedConversionStatus string `valid:"required,in(pending|queued|converting|completed|failed|skipped)"`
		}
		ok, err := govalidator.ValidateStruct(v{ExpectedConversionStatus: *p.ExpectedConversionStatus})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Mp4FileName != nil {
		type v struct {
			Mp4FileName string `valid:"stringlength(0|50)"`
		}
		ok, err := govalidator.ValidateStruct(v{Mp4FileName: *p.Mp4FileName})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Mp4FilePath != nil {
		type v struct {
			Mp4FilePath string `valid:"stringlength(0|500)"`
		}
		ok, err := govalidator.ValidateStruct(v{Mp4FilePath: *p.Mp4FilePath})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.ExpectedConversionStartedAt != nil {
		if p.ExpectedConversionStatus == nil || *p.ExpectedConversionStatus != "converting" {
			fe["expected_conversion_started_at"] = "invalid"
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
