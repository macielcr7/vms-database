package media

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	schedule "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_schedule"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type coverageReadFunc func(context.Context, ports.CoverageFilter) (ports.CoverageReport, error)

func (read coverageReadFunc) ListCoverage(ctx context.Context, f ports.CoverageFilter) (ports.CoverageReport, error) {
	return read(ctx, f)
}

func TestCoveragePageToken(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	filter := ports.CoverageFilter{From: start, To: start.Add(time.Hour), CondominiumID: 11, DvrID: 22, CameraID: 33, PageSize: 1}
	cursor := ports.CoverageCursor{Start: start, ScheduleID: 42, HistoryID: 0}
	token := encodeCoveragePageToken(cursor, filter)
	if strings.ContainsAny(token, "+/=") || len(token) > 256 {
		t.Fatalf("invalid encoding %q", token)
	}
	next := filter
	next.PageSize = 500
	got, err := decodeCoveragePageToken(token, next)
	if err != nil || got == nil || *got != cursor {
		t.Fatalf("decoded %+v, %v", got, err)
	}
	for name, change := range map[string]func(*ports.CoverageFilter){
		"from":      func(f *ports.CoverageFilter) { f.From = f.From.Add(time.Nanosecond) },
		"to":        func(f *ports.CoverageFilter) { f.To = f.To.Add(time.Nanosecond) },
		"tenant":    func(f *ports.CoverageFilter) { f.CondominiumID++ },
		"dvr":       func(f *ports.CoverageFilter) { f.DvrID++ },
		"camera":    func(f *ports.CoverageFilter) { f.CameraID++ },
		"page size": func(f *ports.CoverageFilter) { f.PageSize = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			other := filter
			change(&other)
			if _, err := decodeCoveragePageToken(token, other); err == nil {
				t.Fatal("token accepted for a different query")
			}
		})
	}
	tampered, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	tampered[17] ^= 1
	for _, invalid := range []string{token + "=", token[:20], "\n" + token[1:],
		strings.Repeat("A", 257), base64.RawURLEncoding.EncodeToString(tampered)} {
		if _, err := decodeCoveragePageToken(invalid, filter); err == nil {
			t.Fatal("malformed token accepted")
		}
	}
}

func TestListCoveragePaginationLimits(t *testing.T) {
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	request := &pb.ListRecordingCoverageRequest{
		Context: &commonpb.RequestContext{CondominiumId: 11},
		From:    timestamppb.New(start), To: timestamppb.New(start.Add(time.Hour)),
	}
	var filters []ports.CoverageFilter
	var answer ports.CoverageReport
	h := &MediaHandler{ucCoverage: schedule.CoverageUseCase{Repo: coverageReadFunc(func(ctx context.Context, f ports.CoverageFilter) (ports.CoverageReport, error) {
		filters = append(filters, f)
		return answer, ctx.Err()
	})}}
	if _, err := h.ListRecordingCoverage(t.Context(), request); err != nil || len(filters) != 1 || filters[0].PageSize != 0 {
		t.Fatalf("legacy filter %+v, %v", filters, err)
	}
	request.PageSize = 501
	if _, err := h.ListRecordingCoverage(t.Context(), request); status.Code(err) != codes.InvalidArgument || len(filters) != 1 {
		t.Fatalf("invalid page size reached reader: %+v, %v", filters, err)
	}
	request.PageSize = 500
	answer = ports.CoverageReport{
		Items: []ports.CoverageObservation{{CameraName: strings.Repeat("a", 3<<20), Start: start, End: start.Add(time.Minute)}},
		Next:  &ports.CoverageCursor{Start: start, ScheduleID: 45, HistoryID: 9},
	}
	out, err := h.ListRecordingCoverage(t.Context(), request)
	if err != nil || !out.GetTruncated() || len(out.GetItems()) != 0 || out.GetNextPageToken() != "" {
		t.Fatalf("oversized response not truncated cleanly: %v", err)
	}
	request.PageToken = encodeCoveragePageToken(ports.CoverageCursor{Start: start.Add(-time.Second), ScheduleID: 45}, filters[1])
	if _, err := h.ListRecordingCoverage(t.Context(), request); status.Code(err) != codes.InvalidArgument || len(filters) != 2 {
		t.Fatalf("cursor outside time window reached reader: %+v, %v", filters, err)
	}
	request.PageToken = ""
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.ListRecordingCoverage(ctx, request); status.Code(err) != codes.Canceled {
		t.Fatalf("canceled query: %v", err)
	}
}
