package dvr

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type CreateInput struct {
	Name         string
	IPAddress    string
	Manufacturer string
	Username     string
	Status       string

	Description     string
	CondominiumID   uint64
	Port            int
	Password        string
	Model           string
	FirmwareVersion string
	SerialNumber    string
	MaxChannels     int
}

type CreateUseCase struct {
	Repo portscatalog.DvrWriteRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domaincatalog.Dvr, error) {
	if uc.Repo == nil {
		return domaincatalog.Dvr{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	d, err := domaincatalog.NewDvr(domaincatalog.NewDvrParams{
		Name:            in.Name,
		Description:     in.Description,
		CondominiumID:   in.CondominiumID,
		IPAddress:       in.IPAddress,
		Port:            in.Port,
		Username:        in.Username,
		Password:        in.Password,
		Manufacturer:    in.Manufacturer,
		Model:           in.Model,
		FirmwareVersion: in.FirmwareVersion,
		SerialNumber:    in.SerialNumber,
		Status:          in.Status,
		MaxChannels:     in.MaxChannels,
	})
	if err != nil {
		return domaincatalog.Dvr{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Create(ctx, portscatalog.DvrCreateParams{
		Name:            d.Name,
		Description:     d.Description,
		CondominiumID:   d.CondominiumID,
		IPAddress:       d.IPAddress,
		Port:            d.Port,
		Username:        d.Username,
		Password:        d.Password,
		Manufacturer:    d.Manufacturer,
		Model:           d.Model,
		FirmwareVersion: d.FirmwareVersion,
		SerialNumber:    d.SerialNumber,
		Status:          d.Status,
		MaxChannels:     d.MaxChannels,
	})
}
