package catalog

import (
	"context"

	usecasecamera "github.com/macielcr7/vms-database/internal/application/usecase/catalog/camera"
	usecasecondominium "github.com/macielcr7/vms-database/internal/application/usecase/catalog/condominium"
	usecasedvr "github.com/macielcr7/vms-database/internal/application/usecase/catalog/dvr"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	"google.golang.org/grpc"
)

type CatalogHandler struct {
	catalogpb.UnimplementedVmsDatabaseCatalogServiceServer

	ucListCondominiums  usecasecondominium.ListUseCase
	ucCountCondominiums usecasecondominium.CountUseCase
	ucGetCondominium    usecasecondominium.GetUseCase
	ucCreateCondominium usecasecondominium.CreateUseCase
	ucUpdateCondominium usecasecondominium.UpdateUseCase
	ucDeleteCondominium usecasecondominium.DeleteUseCase
	ucGetDvr            usecasedvr.GetUseCase
	ucGetCam            usecasecamera.GetUseCase
	ucListDvrs          usecasedvr.ListUseCase
	ucCountDvrs         usecasedvr.CountUseCase
	ucCreateDvr         usecasedvr.CreateUseCase
	ucUpdateDvr         usecasedvr.UpdateUseCase
	ucDeleteDvr         usecasedvr.DeleteUseCase
	ucListCams          usecasecamera.ListUseCase
	ucCountCams         usecasecamera.CountUseCase
	ucCreateCam         usecasecamera.CreateUseCase
	ucUpdateCam         usecasecamera.UpdateUseCase
	ucDeleteCam         usecasecamera.DeleteUseCase
}

func NewCatalogHandler(condominiumsRepo portscatalog.CondominiumRepository, dvrsRepo portscatalog.DvrRepository, camerasRepo portscatalog.CameraRepository) *CatalogHandler {
	var countDvrs usecasedvr.CountUseCase
	if repo, ok := dvrsRepo.(interface {
		Count(ctx context.Context, filter portscatalog.DvrListFilter) (uint64, error)
	}); ok {
		countDvrs = usecasedvr.CountUseCase{Repo: repo}
	}

	var countCondominiums usecasecondominium.CountUseCase
	if condominiumsRepo != nil {
		countCondominiums = usecasecondominium.CountUseCase{Repo: condominiumsRepo}
	}

	var countCameras usecasecamera.CountUseCase
	if repo, ok := camerasRepo.(interface {
		Count(ctx context.Context, filter portscatalog.CameraListFilter) (uint64, error)
	}); ok {
		countCameras = usecasecamera.CountUseCase{Repo: repo}
	}

	return &CatalogHandler{
		ucListCondominiums:  usecasecondominium.ListUseCase{Repo: condominiumsRepo},
		ucCountCondominiums: countCondominiums,
		ucGetCondominium:    usecasecondominium.GetUseCase{Repo: condominiumsRepo},
		ucCreateCondominium: usecasecondominium.CreateUseCase{Repo: condominiumsRepo},
		ucUpdateCondominium: usecasecondominium.UpdateUseCase{Repo: condominiumsRepo},
		ucDeleteCondominium: usecasecondominium.DeleteUseCase{Repo: condominiumsRepo},
		ucGetDvr:            usecasedvr.GetUseCase{Repo: dvrsRepo},
		ucGetCam:            usecasecamera.GetUseCase{Repo: camerasRepo},
		ucListDvrs:          usecasedvr.ListUseCase{Repo: dvrsRepo},
		ucCountDvrs:         countDvrs,
		ucCreateDvr:         usecasedvr.CreateUseCase{Repo: dvrsRepo},
		ucUpdateDvr:         usecasedvr.UpdateUseCase{Repo: dvrsRepo},
		ucDeleteDvr:         usecasedvr.DeleteUseCase{Repo: dvrsRepo},

		ucListCams:  usecasecamera.ListUseCase{Repo: camerasRepo},
		ucCountCams: countCameras,
		ucCreateCam: usecasecamera.CreateUseCase{Repo: camerasRepo},
		ucUpdateCam: usecasecamera.UpdateUseCase{Repo: camerasRepo},
		ucDeleteCam: usecasecamera.DeleteUseCase{Repo: camerasRepo},
	}
}

func (h *CatalogHandler) Register(s *grpc.Server) {
	catalogpb.RegisterVmsDatabaseCatalogServiceServer(s, h)
}
