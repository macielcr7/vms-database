package media

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type EvidenceArtifact struct {
	ID                uint64
	Kind              string
	AssetKind         string
	AssetID           uint64
	DvrID             uint64
	CameraID          uint64
	UserID            uint64
	Status            string
	StatusMessage     string
	FileName          string
	FilePath          string
	ContentType       string
	FileSize          uint64
	SnapshotAtSeconds float64
	ClipStartSeconds  float64
	ClipEndSeconds    float64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type EvidenceArtifactCreateParams struct {
	Kind              string `valid:"required,in(snapshot|clip|export)"`
	AssetKind         string `valid:"required,in(recording|replay)"`
	AssetID           uint64 `valid:"required"`
	DvrID             uint64 `valid:"required"`
	CameraID          uint64 `valid:"required"`
	UserID            uint64 `valid:"required"`
	Status            string `valid:"required,in(pending|processing|completed|failed)"`
	StatusMessage     string `valid:"stringlength(0|500)"`
	FileName          string `valid:"required,stringlength(1|120)"`
	FilePath          string `valid:"required,stringlength(1|500)"`
	ContentType       string `valid:"required,stringlength(1|120)"`
	FileSize          uint64
	SnapshotAtSeconds float64
	ClipStartSeconds  float64
	ClipEndSeconds    float64
}

func NewEvidenceArtifactCreateParams(p EvidenceArtifactCreateParams) (EvidenceArtifactCreateParams, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return EvidenceArtifactCreateParams{}, err
	}
	return p, nil
}

func (p *EvidenceArtifactCreateParams) Normalize() {
	p.Kind = strings.ToLower(strings.TrimSpace(p.Kind))
	p.AssetKind = strings.ToLower(strings.TrimSpace(p.AssetKind))
	p.Status = strings.ToLower(strings.TrimSpace(p.Status))
	p.StatusMessage = strings.TrimSpace(p.StatusMessage)
	p.FileName = strings.TrimSpace(p.FileName)
	p.FilePath = strings.TrimSpace(p.FilePath)
	p.ContentType = strings.TrimSpace(p.ContentType)
}

func (p EvidenceArtifactCreateParams) Validate() error {
	fe := validation.FieldErrors{}

	ok, err := govalidator.ValidateStruct(p)
	if !ok || err != nil {
		fe.Merge(validation.ToFieldErrors(err))
	}

	switch p.Kind {
	case "snapshot":
		if p.SnapshotAtSeconds < 0 {
			fe["snapshot_at_seconds"] = "invalid"
		}
	case "clip":
		if p.ClipStartSeconds < 0 {
			fe["clip_start_seconds"] = "invalid"
		}
		if p.ClipEndSeconds <= p.ClipStartSeconds {
			fe["clip_end_seconds"] = "invalid"
		}
	case "export":
		if p.SnapshotAtSeconds < 0 {
			fe["snapshot_at_seconds"] = "invalid"
		}
		if p.ClipStartSeconds < 0 {
			fe["clip_start_seconds"] = "invalid"
		}
		if p.ClipEndSeconds <= p.ClipStartSeconds {
			fe["clip_end_seconds"] = "invalid"
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
