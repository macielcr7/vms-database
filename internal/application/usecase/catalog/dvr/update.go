package dvr

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type UpdateInput struct {
	DvrID uint64
	Patch portscatalog.DvrUpdatePatch
}

type UpdateUseCase struct {
	Repo portscatalog.DvrWriteRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domaincatalog.Dvr, error) {
	if uc.Repo == nil {
		return domaincatalog.Dvr{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.DvrID == 0 {
		return domaincatalog.Dvr{}, fmt.Errorf("%w: dvr_id is required", ErrInvalidInput)
	}
	if in.Patch.ClearCondominium && in.Patch.CondominiumID != nil {
		return domaincatalog.Dvr{}, fmt.Errorf("%w: conflicting condominium fields", ErrInvalidInput)
	}

	dp := domaincatalog.DvrUpdatePatch{
		CondominiumID:   in.Patch.CondominiumID,
		Name:            in.Patch.Name,
		Description:     in.Patch.Description,
		IPAddress:       in.Patch.IPAddress,
		Port:            in.Patch.Port,
		Username:        in.Patch.Username,
		Password:        in.Patch.Password,
		Manufacturer:    in.Patch.Manufacturer,
		Model:           in.Patch.Model,
		FirmwareVersion: in.Patch.FirmwareVersion,
		SerialNumber:    in.Patch.SerialNumber,
		Status:          in.Patch.Status,
		MaxChannels:     in.Patch.MaxChannels,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return domaincatalog.Dvr{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.DvrID, portscatalog.DvrUpdatePatch{
		ExpectedCondominiumID: in.Patch.ExpectedCondominiumID,
		ClearCondominium:      in.Patch.ClearCondominium,
		TransferUserID:        in.Patch.TransferUserID,
		TransferRoleID:        in.Patch.TransferRoleID,
		Name:                  dp.Name,
		Description:           dp.Description,
		CondominiumID:         dp.CondominiumID,
		IPAddress:             dp.IPAddress,
		Port:                  dp.Port,
		Username:              dp.Username,
		Password:              dp.Password,
		Manufacturer:          dp.Manufacturer,
		Model:                 dp.Model,
		FirmwareVersion:       dp.FirmwareVersion,
		SerialNumber:          dp.SerialNumber,
		Status:                dp.Status,
		MaxChannels:           dp.MaxChannels,
	})
}
