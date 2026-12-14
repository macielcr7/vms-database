package media

import (
	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	usecasecamera "github.com/macielcr7/vms-database/internal/application/usecase/catalog/camera"
	usecasedvr "github.com/macielcr7/vms-database/internal/application/usecase/catalog/dvr"
	usecasebulkoperationjob "github.com/macielcr7/vms-database/internal/application/usecase/media/bulk_operation_job"
	usecasecameragroup "github.com/macielcr7/vms-database/internal/application/usecase/media/camera_group"
	usecaseevidenceartifact "github.com/macielcr7/vms-database/internal/application/usecase/media/evidence_artifact"
	usecaselivestreamsession "github.com/macielcr7/vms-database/internal/application/usecase/media/live_stream_session"
	usecaselivewalllayout "github.com/macielcr7/vms-database/internal/application/usecase/media/live_wall_layout"
	usecaseperiodrecording "github.com/macielcr7/vms-database/internal/application/usecase/media/period_recording"
	usecaserecording "github.com/macielcr7/vms-database/internal/application/usecase/media/recording"
	usecaserecordingpolicy "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_policy"
	usecaserecordingpolicybinding "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_policy_binding"
	usecaserecordingschedule "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_schedule"
	usecasereplay "github.com/macielcr7/vms-database/internal/application/usecase/media/replay"
	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
)

type MediaHandler struct {
	mediapb.UnimplementedVmsDatabaseMediaServiceServer

	maintenance           portsmedia.MediaMaintenanceRepository
	ucRecoverAlert        usecasealert.ResolveRecoveredConversionUseCase
	ucCreateRecording     usecaserecording.CreateUseCase
	ucListRecording       usecaserecording.ListUseCase
	ucGetRecording        usecaserecording.GetUseCase
	ucUpdateRecording     usecaserecording.UpdateUseCase
	ucDeleteRecording     usecaserecording.DeleteUseCase
	ucListPendingRec      usecaserecording.ListPendingConversionUseCase
	ucListExpiredRec      usecaserecording.ListExpiredUseCase
	ucCreateReplay        usecasereplay.CreateUseCase
	ucListReplay          usecasereplay.ListUseCase
	ucGetReplay           usecasereplay.GetUseCase
	ucUpdateReplay        usecasereplay.UpdateUseCase
	ucDeleteReplay        usecasereplay.DeleteUseCase
	ucListPendingRep      usecasereplay.ListPendingConversionUseCase
	ucListExpiredRep      usecasereplay.ListExpiredUseCase
	ucCreatePeriod        usecaseperiodrecording.CreateUseCase
	ucListPeriod          usecaseperiodrecording.ListUseCase
	ucGetPeriod           usecaseperiodrecording.GetUseCase
	ucUpdatePeriod        usecaseperiodrecording.UpdateStatusUseCase
	ucGetDvr              usecasedvr.GetUseCase
	ucGetCamera           usecasecamera.GetUseCase
	ucCreateLive          usecaselivestreamsession.CreateUseCase
	ucListLive            usecaselivestreamsession.ListUseCase
	ucGetLive             usecaselivestreamsession.GetUseCase
	ucRenewLive           usecaselivestreamsession.RenewUseCase
	ucUpdateLiveState     usecaselivestreamsession.UpdateStreamStateUseCase
	ucDeleteLive          usecaselivestreamsession.DeleteUseCase
	ucCountActiveLive     usecaselivestreamsession.CountActiveByCameraUseCase
	ucListExpiredLive     usecaselivestreamsession.ListExpiredUseCase
	ucListLayouts         usecaselivewalllayout.ListUseCase
	ucCreateLayout        usecaselivewalllayout.CreateUseCase
	ucUpdateLayout        usecaselivewalllayout.UpdateUseCase
	ucDeleteLayout        usecaselivewalllayout.DeleteUseCase
	ucListGroups          usecasecameragroup.ListUseCase
	ucCreateGroup         usecasecameragroup.CreateUseCase
	ucUpdateGroup         usecasecameragroup.UpdateUseCase
	ucDeleteGroup         usecasecameragroup.DeleteUseCase
	ucListPolicies        usecaserecordingpolicy.ListUseCase
	ucReplacePolicies     usecaserecordingpolicy.ReplaceUseCase
	ucListPolicyBindings  usecaserecordingpolicybinding.ListUseCase
	ucUpsertPolicyBinding usecaserecordingpolicybinding.UpsertUseCase
	ucDeletePolicyBinding usecaserecordingpolicybinding.DeleteUseCase
	ucCreateSchedule      usecaserecordingschedule.CreateUseCase
	ucCoverage            usecaserecordingschedule.CoverageUseCase
	ucGetRecovery         usecaserecordingschedule.GetRecoveryUseCase
	ucSetRecovery         usecaserecordingschedule.SetRecoveryUseCase
	ucListSchedules       usecaserecordingschedule.ListUseCase
	ucUpdateSchedule      usecaserecordingschedule.UpdateUseCase
	ucDeleteSchedule      usecaserecordingschedule.DeleteUseCase
	ucListDueSched        usecaserecordingschedule.ListDueUseCase
	ucUpdateSchedRun      usecaserecordingschedule.UpdateRunUseCase
	ucCreateBulkJob       usecasebulkoperationjob.CreateUseCase
	ucGetBulkJob          usecasebulkoperationjob.GetUseCase
	ucListBulkJobs        usecasebulkoperationjob.ListUseCase
	ucListBulkJobItems    usecasebulkoperationjob.ListItemsUseCase
	ucUpdateBulkJob       usecasebulkoperationjob.UpdateUseCase
	ucUpdateBulkJobItem   usecasebulkoperationjob.UpdateItemUseCase
	ucRecordJobProgress   usecasebulkoperationjob.RecordProgressUseCase
	ucCreateEvidence      usecaseevidenceartifact.CreateUseCase
	ucGetEvidence         usecaseevidenceartifact.GetUseCase
	ucListEvidence        usecaseevidenceartifact.ListUseCase
}

func NewMediaHandler(
	dvrsRepo portscatalog.DvrReadRepository,
	camerasRepo portscatalog.CameraReadRepository,
	recordingsRepo portsmedia.RecordingRepository,
	replayRepo portsmedia.ReplaySessionRepository,
	periodRepo portsmedia.PeriodRecordingRepository,
	liveRepo portsmedia.LiveStreamSessionRepository,
	layoutsRepo portsmedia.LiveWallLayoutRepository,
	cameraGroupsRepo portsmedia.CameraGroupRepository,
	recordingPoliciesRepo portsmedia.RecordingPolicyRepository,
	recordingPolicyBindingsRepo portsmedia.RecordingPolicyBindingRepository,
	schedulesRepo portsmedia.RecordingScheduleRepository,
	bulkJobsRepo portsmedia.BulkOperationJobRepository,
	evidenceRepo portsmedia.EvidenceArtifactRepository,
	clock portstime.Clock,
) *MediaHandler {
	coverage, _ := schedulesRepo.(portsmedia.CoverageRepository)
	recovery, _ := schedulesRepo.(portsmedia.RecoveryRepository)
	return &MediaHandler{
		ucCoverage:            usecaserecordingschedule.CoverageUseCase{Repo: coverage},
		ucGetRecovery:         usecaserecordingschedule.GetRecoveryUseCase{Repo: recovery},
		ucSetRecovery:         usecaserecordingschedule.SetRecoveryUseCase{Repo: recovery},
		ucCreateRecording:     usecaserecording.CreateUseCase{Repo: recordingsRepo},
		ucListRecording:       usecaserecording.ListUseCase{Repo: recordingsRepo},
		ucGetRecording:        usecaserecording.GetUseCase{Repo: recordingsRepo},
		ucUpdateRecording:     usecaserecording.UpdateUseCase{Repo: recordingsRepo},
		ucDeleteRecording:     usecaserecording.DeleteUseCase{Repo: recordingsRepo},
		ucListPendingRec:      usecaserecording.ListPendingConversionUseCase{Repo: recordingsRepo},
		ucListExpiredRec:      usecaserecording.ListExpiredUseCase{Repo: recordingsRepo},
		ucCreateReplay:        usecasereplay.CreateUseCase{Repo: replayRepo},
		ucListReplay:          usecasereplay.ListUseCase{Repo: replayRepo},
		ucGetReplay:           usecasereplay.GetUseCase{Repo: replayRepo},
		ucUpdateReplay:        usecasereplay.UpdateUseCase{Repo: replayRepo},
		ucDeleteReplay:        usecasereplay.DeleteUseCase{Repo: replayRepo},
		ucListPendingRep:      usecasereplay.ListPendingConversionUseCase{Repo: replayRepo},
		ucListExpiredRep:      usecasereplay.ListExpiredUseCase{Repo: replayRepo},
		ucCreatePeriod:        usecaseperiodrecording.CreateUseCase{Repo: periodRepo},
		ucListPeriod:          usecaseperiodrecording.ListUseCase{Repo: periodRepo},
		ucGetPeriod:           usecaseperiodrecording.GetUseCase{Repo: periodRepo},
		ucUpdatePeriod:        usecaseperiodrecording.UpdateStatusUseCase{Repo: periodRepo},
		ucGetDvr:              usecasedvr.GetUseCase{Repo: dvrsRepo},
		ucGetCamera:           usecasecamera.GetUseCase{Repo: camerasRepo},
		ucCreateLive:          usecaselivestreamsession.CreateUseCase{Repo: liveRepo, Clock: clock},
		ucListLive:            usecaselivestreamsession.ListUseCase{Repo: liveRepo, Clock: clock},
		ucGetLive:             usecaselivestreamsession.GetUseCase{Repo: liveRepo},
		ucRenewLive:           usecaselivestreamsession.RenewUseCase{Repo: liveRepo},
		ucUpdateLiveState:     usecaselivestreamsession.UpdateStreamStateUseCase{Repo: liveRepo, Clock: clock},
		ucDeleteLive:          usecaselivestreamsession.DeleteUseCase{Repo: liveRepo},
		ucCountActiveLive:     usecaselivestreamsession.CountActiveByCameraUseCase{Repo: liveRepo, Clock: clock},
		ucListExpiredLive:     usecaselivestreamsession.ListExpiredUseCase{Repo: liveRepo, Clock: clock},
		ucListLayouts:         usecaselivewalllayout.ListUseCase{Repo: layoutsRepo},
		ucCreateLayout:        usecaselivewalllayout.CreateUseCase{Repo: layoutsRepo},
		ucUpdateLayout:        usecaselivewalllayout.UpdateUseCase{Repo: layoutsRepo},
		ucDeleteLayout:        usecaselivewalllayout.DeleteUseCase{Repo: layoutsRepo},
		ucListGroups:          usecasecameragroup.ListUseCase{Repo: cameraGroupsRepo},
		ucCreateGroup:         usecasecameragroup.CreateUseCase{Repo: cameraGroupsRepo},
		ucUpdateGroup:         usecasecameragroup.UpdateUseCase{Repo: cameraGroupsRepo},
		ucDeleteGroup:         usecasecameragroup.DeleteUseCase{Repo: cameraGroupsRepo},
		ucListPolicies:        usecaserecordingpolicy.ListUseCase{Repo: recordingPoliciesRepo},
		ucReplacePolicies:     usecaserecordingpolicy.ReplaceUseCase{Repo: recordingPoliciesRepo},
		ucListPolicyBindings:  usecaserecordingpolicybinding.ListUseCase{Repo: recordingPolicyBindingsRepo},
		ucUpsertPolicyBinding: usecaserecordingpolicybinding.UpsertUseCase{Repo: recordingPolicyBindingsRepo},
		ucDeletePolicyBinding: usecaserecordingpolicybinding.DeleteUseCase{Repo: recordingPolicyBindingsRepo},
		ucCreateSchedule:      usecaserecordingschedule.CreateUseCase{Repo: schedulesRepo, Clock: clock},
		ucListSchedules:       usecaserecordingschedule.ListUseCase{Repo: schedulesRepo},
		ucUpdateSchedule:      usecaserecordingschedule.UpdateUseCase{Repo: schedulesRepo, Clock: clock},
		ucDeleteSchedule:      usecaserecordingschedule.DeleteUseCase{Repo: schedulesRepo},
		ucListDueSched:        usecaserecordingschedule.ListDueUseCase{Repo: schedulesRepo},
		ucUpdateSchedRun:      usecaserecordingschedule.UpdateRunUseCase{Repo: schedulesRepo},
		ucCreateBulkJob:       usecasebulkoperationjob.CreateUseCase{Repo: bulkJobsRepo},
		ucGetBulkJob:          usecasebulkoperationjob.GetUseCase{Repo: bulkJobsRepo},
		ucListBulkJobs:        usecasebulkoperationjob.ListUseCase{Repo: bulkJobsRepo},
		ucListBulkJobItems:    usecasebulkoperationjob.ListItemsUseCase{Repo: bulkJobsRepo},
		ucUpdateBulkJob:       usecasebulkoperationjob.UpdateUseCase{Repo: bulkJobsRepo},
		ucUpdateBulkJobItem:   usecasebulkoperationjob.UpdateItemUseCase{Repo: bulkJobsRepo},
		ucRecordJobProgress:   usecasebulkoperationjob.RecordProgressUseCase{Repo: bulkJobsRepo},
		ucCreateEvidence:      usecaseevidenceartifact.CreateUseCase{Repo: evidenceRepo},
		ucGetEvidence:         usecaseevidenceartifact.GetUseCase{Repo: evidenceRepo},
		ucListEvidence:        usecaseevidenceartifact.ListUseCase{Repo: evidenceRepo},
	}
}

func (h *MediaHandler) Register(s *grpc.Server) {
	mediapb.RegisterVmsDatabaseMediaServiceServer(s, h)
}
