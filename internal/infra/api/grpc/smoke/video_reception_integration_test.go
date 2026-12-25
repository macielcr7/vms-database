//go:build integration

package smoke_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestSmoke_VmsDatabaseVideoReception(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	client := systempb.NewVmsDatabaseSystemServiceClient(conn)
	condo, dvr, camera := seedLiveScope(t, db)
	otherCondo, _, foreignCamera := seedLiveScope(t, db)
	otherCamera := insertRPCFixture(t, db, "INSERT INTO cameras (dvr_id,channel,name) VALUES (?,2,'Câmera sintética vizinha')", dvr)
	firstOwner := seedReceptionActor(t, db, 4, condo)
	secondOwner := seedReceptionActor(t, db, 4, condo)
	otherOwner := seedReceptionActor(t, db, 4, otherCondo)
	globalAdmin := seedReceptionActor(t, db, 1, 0)
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE resource_type='camera' AND resource_id=?", camera)

	var serverNow time.Time
	if err := db.QueryRowContext(t.Context(), "SELECT UTC_TIMESTAMP(6)").Scan(&serverNow); err != nil {
		t.Fatalf("consultar relógio da fixture: %v", err)
	}
	serverNow = serverNow.UTC().Truncate(time.Second)
	firstAt := serverNow.Add(-24 * time.Second)
	createdAt := firstAt.Add(-time.Minute)
	expiresAt := serverNow.Add(10 * time.Minute)
	mainSession := seedReceptionSession(t, db, dvr, camera, firstOwner.UserId, "main", createdAt, createdAt, expiresAt)
	subSession := seedReceptionSession(t, db, dvr, camera, secondOwner.UserId, "sub", createdAt, createdAt, expiresAt)
	expired := seedReceptionSession(t, db, dvr, camera, firstOwner.UserId, "main", createdAt, createdAt, firstAt.Add(-time.Second))
	stopped := seedReceptionSession(t, db, dvr, camera, firstOwner.UserId, "main", createdAt, createdAt, expiresAt)
	if _, err := db.ExecContext(t.Context(), "UPDATE live_stream_sessions SET stopped_at=? WHERE id=?", firstAt.Add(-time.Second), stopped); err != nil {
		t.Fatalf("marcar a sessão sintética como parada: %v", err)
	}
	switched := seedReceptionSession(t, db, dvr, camera, firstOwner.UserId, "main", createdAt, firstAt.Add(time.Second), expiresAt)
	globalSession := seedReceptionSession(t, db, dvr, camera, globalAdmin.UserId, "main", createdAt, createdAt, expiresAt)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	mainLoss := receptionWindow(mainSession, camera, "main", firstAt, 98, 2)
	subLoss := receptionWindow(subSession, camera, "sub", firstAt, 190, 10)

	report := func(ctx *commonpb.RequestContext, samples ...*systempb.VideoReceptionSample) (*systempb.ReportVideoReceptionResponse, error) {
		rpcCtx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		return client.ReportVideoReception(rpcCtx, &systempb.ReportVideoReceptionRequest{Context: ctx, Items: samples})
	}
	read := func(actor *commonpb.RequestContext, id uint64, days uint32) (*systempb.ListVideoReceptionResponse, error) {
		return client.ListVideoReception(ctx, &systempb.ListVideoReceptionRequest{Context: actor, CameraId: id, Days: days})
	}

	t.Run("permite somente chamadas autenticadas do Gateway", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			actor *commonpb.RequestContext
		}{
			{name: "sem contexto"},
			{name: "outra origem", actor: &commonpb.RequestContext{SourceService: "vms-engine", UserId: firstOwner.UserId}},
			{name: "sem usuário", actor: &commonpb.RequestContext{SourceService: "vms-gateway"}},
			{name: "síndico sem condomínio", actor: &commonpb.RequestContext{SourceService: "vms-gateway", UserId: firstOwner.UserId, RoleId: 4}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := report(tc.actor, mainLoss); status.Code(err) != codes.PermissionDenied {
					t.Errorf("envio sem autorização: código=%v erro=%v", status.Code(err), err)
				}
				if _, err := read(tc.actor, camera, 1); status.Code(err) != codes.PermissionDenied {
					t.Errorf("consulta sem autorização: código=%v erro=%v", status.Code(err), err)
				}
			})
		}
		if _, err := read(otherOwner, camera, 1); status.Code(err) != codes.NotFound {
			t.Errorf("câmera de outro condomínio: código=%v erro=%v", status.Code(err), err)
		}
		if _, err := read(firstOwner, camera, 2); status.Code(err) != codes.InvalidArgument {
			t.Errorf("período fora das opções: código=%v erro=%v", status.Code(err), err)
		}
	})

	t.Run("ignora janelas fora do vínculo da sessão", func(t *testing.T) {
		wrongScope := &commonpb.RequestContext{SourceService: "vms-gateway", UserId: firstOwner.UserId, RoleId: 4, CondominiumId: otherCondo}
		for _, tc := range []struct {
			name   string
			actor  *commonpb.RequestContext
			sample *systempb.VideoReceptionSample
		}{
			{"outro usuário do mesmo condomínio", secondOwner, mainLoss},
			{"dono com escopo de outro condomínio", wrongScope, mainLoss},
			{"sessão de outra câmera", firstOwner, receptionWindow(mainSession, otherCamera, "main", firstAt, 98, 2)},
			{"perfil diferente do efetivo", firstOwner, receptionWindow(mainSession, camera, "sub", firstAt, 98, 2)},
			{"sessão expirada", firstOwner, receptionWindow(expired, camera, "main", firstAt, 98, 2)},
			{"sessão parada", firstOwner, receptionWindow(stopped, camera, "main", firstAt, 98, 2)},
			{"janela anterior à troca", firstOwner, receptionWindow(switched, camera, "main", firstAt, 98, 2)},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out, err := report(tc.actor, tc.sample)
				if err != nil || out.GetAccepted() != 0 {
					t.Errorf("janela fora do vínculo: aceitas=%d erro=%v", out.GetAccepted(), err)
				}
			})
		}
	})

	t.Run("rejeita formato inválido antes de persistir o lote", func(t *testing.T) {
		tooShort := receptionWindow(mainSession, camera, "main", firstAt, 98, 2)
		tooShort.DurationMs = 3999
		for name, batch := range map[string][]*systempb.VideoReceptionSample{
			"duração abaixo do mínimo":     {tooShort},
			"menos de cem pacotes":         {receptionWindow(mainSession, camera, "main", firstAt, 97, 2)},
			"perfil inválido":              {receptionWindow(mainSession, camera, "auto", firstAt, 98, 2)},
			"duas janelas da mesma sessão": {mainLoss, mainLoss},
		} {
			t.Run(name, func(t *testing.T) {
				if _, err := report(firstOwner, batch...); status.Code(err) != codes.InvalidArgument {
					t.Errorf("lote inválido: código=%v erro=%v", status.Code(err), err)
				}
			})
		}
	})

	historical := seedReceptionHistory(t, db, camera, serverNow)
	seedReceptionHistory(t, db, otherCamera, serverNow)
	var accepted []*systempb.VideoReceptionSample
	expectAccepted := func(actor *commonpb.RequestContext, sample *systempb.VideoReceptionSample) {
		t.Helper()
		out, err := report(actor, sample)
		if err != nil || out.GetAccepted() != 1 {
			t.Fatalf("gravar janela de 4 s: aceitas=%d erro=%v", out.GetAccepted(), err)
		}
		accepted = append(accepted, sample)
	}
	checkHistory := func(days uint32, open bool) {
		t.Helper()
		out, err := read(firstOwner, camera, days)
		if err != nil || out.GetAlertOpen() != open {
			t.Fatalf("histórico de %d dia(s): alerta aberto=%v, esperado=%v, erro=%v", days, out.GetAlertOpen(), open, err)
		}
		expected := append([]*systempb.VideoReceptionSample{}, accepted...)
		cutoff := serverNow.Add(-time.Duration(days) * 24 * time.Hour)
		for _, sample := range historical {
			if sample.GetObservedAt().AsTime().After(cutoff) {
				expected = append(expected, sample)
			}
		}
		assertReceptionHours(t, out.GetItems(), expected)
	}

	checkHistory(1, false)
	expectAccepted(firstOwner, mainLoss)
	expectAccepted(secondOwner, subLoss)
	checkHistory(1, false)
	overlap := receptionWindow(mainSession, camera, "main", firstAt.Add(2*time.Second), 80, 20)
	if out, err := report(firstOwner, overlap); err != nil || out.GetAccepted() != 0 {
		t.Fatalf("janela sobreposta: aceitas=%d erro=%v", out.GetAccepted(), err)
	}

	secondAt := firstAt.Add(4 * time.Second)
	mainSecond := receptionWindow(mainSession, camera, "main", secondAt, 98, 2)
	subSecond := receptionWindow(subSession, camera, "sub", secondAt, 190, 10)
	contend := func(t *testing.T, history []*systempb.VideoReceptionSample, first, second *systempb.VideoReceptionSample) []*systempb.VideoReceptionSample {
		t.Helper()
		counts := [2]uint32{}
		for _, result := range collectControlResults(t, runControlContenders(func(worker int) (uint32, error) {
			if worker%2 == 0 {
				out, err := report(firstOwner, first)
				return out.GetAccepted(), err
			}
			out, err := report(secondOwner, second)
			return out.GetAccepted(), err
		})) {
			counts[result.worker%2] += result.out
		}
		if counts != [2]uint32{1, 1} {
			t.Fatalf("concorrência e reenvios: aceitas por sessão=%v, esperadas [1 1]", counts)
		}
		return append(history, first, second)
	}
	accepted = contend(t, accepted, mainSecond, subSecond)
	checkHistory(1, true)
	alertID := assertReceptionAlert(t, db, camera, 0, false)

	if out, err := report(firstOwner, mainLoss); err != nil || out.GetAccepted() != 0 {
		t.Fatalf("reenvio antigo: aceitas=%d erro=%v", out.GetAccepted(), err)
	}
	expectAccepted(secondOwner, receptionWindow(subSession, camera, "sub", firstAt.Add(8*time.Second), 190, 10))
	for step := 2; step <= 4; step++ {
		at := firstAt.Add(time.Duration(step*4) * time.Second)
		expectAccepted(firstOwner, receptionWindow(mainSession, camera, "main", at, 200, 0))
		checkHistory(1, true)
	}
	assertReceptionAlert(t, db, camera, alertID, false)

	for step := 3; step <= 4; step++ {
		at := firstAt.Add(time.Duration(step*4) * time.Second)
		expectAccepted(secondOwner, receptionWindow(subSession, camera, "sub", at, 199, 1))
		checkHistory(1, true)
	}
	accepted = contend(t, accepted,
		receptionWindow(mainSession, camera, "main", firstAt.Add(24*time.Second), 200, 0),
		receptionWindow(subSession, camera, "sub", firstAt.Add(20*time.Second), 199, 1),
	)
	for _, days := range []uint32{1, 7, 30} {
		checkHistory(days, false)
	}
	assertReceptionAlert(t, db, camera, alertID, true)

	t.Run("administrador global sem condomínio envia e consulta", func(t *testing.T) {
		out, err := report(globalAdmin, receptionWindow(switched, camera, "main", serverNow, 98, 2))
		if err != nil || out.GetAccepted() != 0 {
			t.Fatalf("administrador enviou por sessão de outro dono: aceitas=%d erro=%v", out.GetAccepted(), err)
		}
		window := receptionWindow(globalSession, camera, "main", serverNow, 120, 0)
		out, err = report(globalAdmin, window)
		if err != nil || out.GetAccepted() != 1 {
			t.Fatalf("gravar janela do administrador global: aceitas=%d erro=%v", out.GetAccepted(), err)
		}
		accepted = append(accepted, window)
		history, err := read(globalAdmin, camera, 1)
		if err != nil || history.GetAlertOpen() {
			t.Fatalf("consulta global: alerta aberto=%v erro=%v", history.GetAlertOpen(), err)
		}
		assertReceptionHours(t, history.GetItems(), accepted)
		history, err = read(globalAdmin, foreignCamera, 1)
		if err != nil || len(history.GetItems()) != 0 || history.GetAlertOpen() {
			t.Fatalf("consulta global de outro condomínio: itens=%d alerta aberto=%v erro=%v",
				len(history.GetItems()), history.GetAlertOpen(), err)
		}
	})

	t.Run("lote completo e reenvio", func(t *testing.T) {
		samples := make([]*systempb.VideoReceptionSample, 64)
		for i := range samples {
			profile := []string{"main", "sub"}[i%2]
			session := seedReceptionSession(t, db, dvr, otherCamera, firstOwner.UserId, profile, createdAt, createdAt, expiresAt)
			samples[i] = receptionWindow(session, otherCamera, profile, serverNow, 120, 0)
		}
		for _, want := range []uint32{64, 0} {
			started := time.Now()
			result, err := report(firstOwner, samples...)
			if err != nil || result.GetAccepted() != want {
				t.Fatalf("lote de 64 sessões: esperado %d, aceitas=%d erro=%v", want, result.GetAccepted(), err)
			}
			t.Logf("lote de 64 sessões, aceitas=%d em %s", want, time.Since(started))
		}
		hours, err := read(firstOwner, otherCamera, 1)
		if err != nil || hours.GetAlertOpen() {
			t.Fatal(err, hours.GetAlertOpen())
		}
		assertReceptionHours(t, hours.GetItems(), samples)
		if _, err := report(firstOwner, append(samples, mainLoss)...); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("lote excessivo: %v", err)
		}
	})

	t.Run("reabre uma vez quando o espectador degradado retorna após recuperação por outra sessão", func(t *testing.T) {
		id := insertRPCFixture(t, db, "INSERT INTO cameras (dvr_id,channel,name) VALUES (?,3,'Câmera de reincidência')", dvr)
		clearControlFixture(t, db, "DELETE FROM system_alerts WHERE resource_type='camera' AND resource_id=?", id)
		a := seedReceptionSession(t, db, dvr, id, firstOwner.UserId, "sub", createdAt, createdAt, expiresAt)
		b := seedReceptionSession(t, db, dvr, id, secondOwner.UserId, "sub", createdAt, createdAt, expiresAt)
		var windows []*systempb.VideoReceptionSample
		window := func(session uint64, ago time.Duration, lost uint32) *systempb.VideoReceptionSample {
			return receptionWindow(session, id, "sub", serverNow.Add(-ago), 200-lost, lost)
		}
		send := func(owner *commonpb.RequestContext, sample *systempb.VideoReceptionSample) {
			t.Helper()
			result, err := report(owner, sample)
			if err != nil || result.GetAccepted() != 1 {
				t.Fatalf("gravar janela: aceitas=%d erro=%v", result.GetAccepted(), err)
			}
			windows = append(windows, sample)
		}
		check := func(open bool) {
			t.Helper()
			history, err := read(firstOwner, id, 1)
			if err != nil || history.GetAlertOpen() != open {
				t.Fatalf("alerta aberto=%v esperado=%v erro=%v", history.GetAlertOpen(), open, err)
			}
			assertReceptionHours(t, history.GetItems(), windows)
		}

		send(firstOwner, window(a, 32*time.Second, 6))
		send(firstOwner, window(a, 28*time.Second, 6))
		check(true)
		first := assertReceptionAlert(t, db, id, 0, false)

		// Age the detector past its 45-second freshness limit without expiring
		// the live session or delaying the smoke test.
		if _, err := db.ExecContext(t.Context(), "UPDATE system_camera_video_reception_sessions SET observed_at=? WHERE session_id=?", serverNow.Add(-50*time.Second), a); err != nil {
			t.Fatal(err)
		}
		send(secondOwner, window(b, 16*time.Second, 0))
		send(secondOwner, window(b, 12*time.Second, 0))
		check(true)
		send(secondOwner, window(b, 8*time.Second, 0))
		check(false)
		assertReceptionAlert(t, db, id, first, true)

		// This delayed window is still within 30 seconds of A's last sample,
		// but the detector already expired on the server before delivery.
		send(firstOwner, window(a, 24*time.Second, 6))
		check(false)
		windows = contend(t, windows, window(a, 0, 6), window(b, 0, 0))
		check(true)
		assertReceptionAlertAfter(t, db, id, first, 0, false)
	})
}

func seedReceptionActor(t *testing.T, db *mysqldb.DB, role, condo uint64) *commonpb.RequestContext {
	t.Helper()
	name := fmt.Sprintf("reception-fixture-%d", time.Now().UnixNano())
	var scope any
	if condo != 0 {
		scope = condo
	}
	id := insertRPCFixture(t, db, `
INSERT INTO users (username, email, password_hash, full_name, role_id, condominium_id, status)
VALUES (?, ?, 'fixture', 'Operador sintético', ?, ?, 'active')`, name, name+"@example.test", role, scope)
	clearControlFixture(t, db, "DELETE FROM users WHERE id=?", id)
	return &commonpb.RequestContext{SourceService: "vms-gateway", UserId: id, RoleId: role, CondominiumId: condo}
}

func seedReceptionSession(t *testing.T, db *mysqldb.DB, dvr, camera, owner uint64, profile string, created, switched, expires time.Time) uint64 {
	t.Helper()
	return insertRPCFixture(t, db, `
INSERT INTO live_stream_sessions (dvr_id, camera_id, user_id, requested_stream_type, effective_stream_type,
  created_at, stream_switched_at, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, dvr, camera, owner, profile, profile, created, switched, expires)
}

func seedReceptionHistory(t *testing.T, db *mysqldb.DB, camera uint64, now time.Time) []*systempb.VideoReceptionSample {
	t.Helper()
	var samples []*systempb.VideoReceptionSample
	for _, daysAgo := range []int{2, 8} {
		hour := now.Truncate(time.Hour).Add(-time.Duration(daysAgo) * 24 * time.Hour)
		at := hour.Add(30 * time.Minute)
		if _, err := db.ExecContext(t.Context(), `
INSERT INTO system_camera_video_reception_hours
  (camera_id, hour_start, profile, window_count, received_packets, lost_packets, loss_windows, last_observed_at)
VALUES (?, ?, 'sub', 1, 196, 4, 1, ?)`, camera, hour, at); err != nil {
			t.Fatalf("inserir grupo horário sintético de %d dias atrás: %v", daysAgo, err)
		}
		samples = append(samples, receptionWindow(0, camera, "sub", at, 196, 4))
	}
	return samples
}

func receptionWindow(session, camera uint64, profile string, at time.Time, received, lost uint32) *systempb.VideoReceptionSample {
	return &systempb.VideoReceptionSample{
		SessionId: session, CameraId: camera, Profile: profile, ObservedAt: timestamppb.New(at),
		Received: received, Lost: lost, DurationMs: 4000,
	}
}

func assertReceptionHours(t *testing.T, items []*systempb.VideoReceptionHour, samples []*systempb.VideoReceptionSample) {
	t.Helper()
	type key struct {
		hour    time.Time
		profile string
	}
	type totals struct {
		windows, received, lost, lossWindows uint64
		last                                 time.Time
	}
	expected := map[key]totals{}
	for _, sample := range samples {
		at := sample.GetObservedAt().AsTime()
		k := key{hour: at.Truncate(time.Hour), profile: sample.GetProfile()}
		sum := expected[k]
		received, lost := uint64(sample.GetReceived()), uint64(sample.GetLost())
		sum.windows++
		sum.received += received
		sum.lost += lost
		if lost*100 >= 2*(received+lost) {
			sum.lossWindows++
		}
		if at.After(sum.last) {
			sum.last = at
		}
		expected[k] = sum
	}
	if len(items) != len(expected) {
		t.Fatalf("quantidade de grupos hora/perfil=%d, esperada=%d", len(items), len(expected))
	}
	for _, item := range items {
		k := key{hour: item.GetHourStart().AsTime(), profile: item.GetProfile()}
		want, exists := expected[k]
		got := totals{
			windows: item.GetWindows(), received: item.GetReceived(), lost: item.GetLost(),
			lossWindows: item.GetLossWindows(), last: item.GetLastObservedAt().AsTime(),
		}
		if !exists || got != want {
			t.Fatalf("grupo %v: totais=%+v, esperados=%+v", k, got, want)
		}
		delete(expected, k)
	}
}

func assertReceptionAlert(t *testing.T, db *mysqldb.DB, camera, expectedID uint64, resolved bool) uint64 {
	t.Helper()
	return assertReceptionAlertAfter(t, db, camera, 0, expectedID, resolved)
}

func assertReceptionAlertAfter(t *testing.T, db *mysqldb.DB, camera, afterID, expectedID uint64, resolved bool) uint64 {
	t.Helper()
	var count int
	var id uint64
	var resolutions int
	err := db.QueryRowContext(t.Context(), `
SELECT COUNT(*), COALESCE(MIN(id), 0), COALESCE(SUM(resolved), 0)
FROM system_alerts
WHERE resource_type='camera' AND resource_id=? AND source='vms-admin-ui' AND alert_type='WEBRTC_PACKET_LOSS' AND id>?`, camera, afterID).
		Scan(&count, &id, &resolutions)
	wantResolutions := 0
	if resolved {
		wantResolutions = 1
	}
	if err != nil || count != 1 || id == 0 || (expectedID != 0 && id != expectedID) || resolutions != wantResolutions {
		t.Fatalf("alerta da câmera: quantidade=%d id=%d resoluções=%d erro=%v", count, id, resolutions, err)
	}
	var openings, closings int
	err = db.QueryRowContext(t.Context(), `
SELECT COALESCE(SUM(event_type='opened'), 0), COALESCE(SUM(event_type='resolved'), 0)
FROM system_device_health_events WHERE alert_id=?`, id).Scan(&openings, &closings)
	if err != nil || openings != 1 || closings != wantResolutions {
		t.Fatalf("histórico do alerta: aberturas=%d resoluções=%d erro=%v", openings, closings, err)
	}
	return id
}
