//go:build integration

package smoke_test

import (
	"context"
	"strings"
	"testing"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBulkOperationJobProgressMySQL(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	jobID := seedBulkJob(t, db, media, 5, true).GetId()
	startProgressFixture(t, media, jobID)
	now := time.Now().UTC().Truncate(time.Second)
	processedAt := timestamppb.New(now)
	batch := func(items ...*mediapb.BulkOperationJobItemResult) *mediapb.RecordBulkOperationJobProgressRequest {
		return &mediapb.RecordBulkOperationJobProgressRequest{JobId: jobID, Items: items, ProcessedAt: processedAt}
	}
	getJob := func() *mediapb.BulkOperationJob {
		resp, err := media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: jobID})
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetJob()
	}
	itemOne := progressFixtureResult(1, "completed", "resultado persistido anteriormente")
	_, err := media.UpdateBulkOperationJobItem(t.Context(), &mediapb.UpdateBulkOperationJobItemRequest{
		JobId: jobID, ResourceKind: itemOne.GetResourceKind(), ResourceId: itemOne.GetResourceId(),
		Status: itemOne.GetStatus(), ResultMessage: itemOne.GetResultMessage(),
		ProcessedAt: timestamppb.New(now.Add(-time.Minute)),
	})
	if err != nil {
		t.Fatal(err)
	}
	first := batch(itemOne, progressFixtureResult(2, "failed", "falha no agendamento"))
	for range 2 {
		resp, err := media.RecordBulkOperationJobProgress(t.Context(), first)
		if err != nil || resp.GetJob().GetStatus() != "running" || resp.GetJob().GetProcessedItems() != 2 || resp.GetJob().GetSucceededItems() != 1 || resp.GetJob().GetFailedItems() != 1 {
			t.Fatalf("record/replay: %v, %v", resp, err)
		}
	}
	_, err = media.RecordBulkOperationJobProgress(t.Context(), batch(progressFixtureResult(3, "completed", "agenda criada"), progressFixtureResult(99, "failed", "item inexistente")))
	if status.Code(err) != codes.NotFound {
		t.Fatalf("missing batch item: %v", err)
	}
	toFinish := batch(progressFixtureResult(3, "completed", "agenda criada"))
	toFinish.Completion = &mediapb.BulkOperationJobCompletion{StatusMessage: "resultado final", CompletedAt: processedAt}
	_, err = media.RecordBulkOperationJobProgress(t.Context(), toFinish)
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("completion with unfinished items: %v", err)
	}
	toFinish.Items = append(toFinish.Items, progressFixtureResult(4, "completed", "agenda atualizada"), progressFixtureResult(5, "completed", "agenda criada"))
	// The valid protobuf timestamp exceeds MySQL's TIMESTAMP range and makes the
	// completion statement fail after the item statement succeeds.
	toFinish.Completion.CompletedAt = timestamppb.New(time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC))
	_, err = media.RecordBulkOperationJobProgress(t.Context(), toFinish)
	if status.Code(err) != codes.Internal {
		t.Fatalf("failed SQL completion: %v", err)
	}
	if snapshot := getJob(); snapshot.GetProcessedItems() != 2 || snapshot.GetItems()[2].GetStatus() != "pending" || snapshot.GetItems()[4].GetStatus() != "pending" {
		t.Fatalf("rejected batches changed durable progress: %v", snapshot)
	}

	lock, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	var lockedItem uint64
	if err := lock.QueryRowContext(t.Context(), "SELECT id FROM bulk_operation_job_items WHERE job_id = ? AND resource_kind = 'fixture' AND resource_id = 3 FOR UPDATE", jobID).Scan(&lockedItem); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	_, err = media.RecordBulkOperationJobProgress(cancelled, batch(toFinish.Items[0]))
	cancel()
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("blocked result after cancellation: %v", err)
	}
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	if snapshot := getJob(); snapshot.GetProcessedItems() != 2 || snapshot.GetItems()[2].GetStatus() != "pending" {
		t.Fatalf("cancelled batch changed durable progress: %v", snapshot)
	}

	pending := "pending"
	_, err = media.UpdateBulkOperationJob(t.Context(), &mediapb.UpdateBulkOperationJobRequest{JobId: jobID, Status: &pending, SummaryOnly: true})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("legacy aggregate mutation after progress: %v", err)
	}
	_, err = media.UpdateBulkOperationJobItem(t.Context(), &mediapb.UpdateBulkOperationJobItemRequest{JobId: jobID, ResourceKind: "fixture", ResourceId: 1, Status: "failed"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("legacy item mutation after progress: %v", err)
	}

	toFinish.Completion.CompletedAt = processedAt
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, req := range []*mediapb.RecordBulkOperationJobProgressRequest{toFinish, batch(progressFixtureResult(3, "failed", "resultado concorrente"))} {
		go func() {
			<-start
			_, err := media.RecordBulkOperationJobProgress(t.Context(), req)
			results <- err
		}()
	}
	close(start)
	var successes, conflicts int
	for range 2 {
		switch err := <-results; status.Code(err) {
		case codes.OK:
			successes++
		case codes.FailedPrecondition:
			conflicts++
		default:
			t.Fatalf("concurrent progress: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent outcomes: successes=%d conflicts=%d", successes, conflicts)
	}
	if snapshot := getJob(); snapshot.GetStatus() == "running" {
		if snapshot.GetProcessedItems() != 3 || snapshot.GetItems()[2].GetStatus() != "failed" || snapshot.GetItems()[3].GetStatus() != "pending" || snapshot.GetItems()[4].GetStatus() != "pending" {
			t.Fatalf("losing batch changed durable progress: %v", snapshot)
		}
		toFinish.Items = toFinish.Items[1:]
	}
	resp, err := media.RecordBulkOperationJobProgress(t.Context(), toFinish)
	if err != nil || resp.GetJob().GetStatus() != "partial" || resp.GetJob().GetProcessedItems() != 5 || resp.GetJob().GetCompletedAt().GetSeconds() != now.Unix() {
		t.Fatalf("final result after resume: %v, %v", resp, err)
	}
	toFinish.ProcessedAt = timestamppb.New(now.Add(time.Minute))
	toFinish.Completion.CompletedAt = toFinish.ProcessedAt
	resp, err = media.RecordBulkOperationJobProgress(t.Context(), toFinish)
	if err != nil || resp.GetJob().GetCompletedAt().GetSeconds() != now.Unix() {
		t.Fatalf("completion replay changed timestamp: %v, %v", resp, err)
	}
	final := getJob()
	if final.GetStatusMessage() != "resultado final" || final.GetItems()[0].GetProcessedAt().GetSeconds() != now.Add(-time.Minute).Unix() || final.GetItems()[3].GetProcessedAt().GetSeconds() != now.Unix() {
		t.Fatalf("did not preserve original item results and timestamps: %v", final)
	}
	var succeeded, failed uint32
	for _, item := range final.GetItems() {
		switch item.GetStatus() {
		case "completed":
			succeeded++
		case "failed":
			failed++
		default:
			t.Fatalf("unexpected terminal item: %v", item)
		}
	}
	if final.GetSucceededItems() != succeeded || final.GetFailedItems() != failed {
		t.Fatalf("terminal counters differ from durable items: %v", final)
	}
}

func TestBulkOperationJobProgressLimitsMySQL(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	job := seedBulkJob(t, db, media, portsmedia.MaxBulkOperationJobProgressItems+8, true)
	startProgressFixture(t, media, job.GetId())
	items := make([]*mediapb.BulkOperationJobItemResult, job.GetTotalItems())
	for i := range items {
		items[i] = progressFixtureResult(uint64(i+1), "completed", "created")
	}
	large := make([]*mediapb.BulkOperationJobItemResult, 9)
	for i := range large {
		large[i] = progressFixtureResult(uint64(i+1), "failed", strings.Repeat("é", portsmedia.MaxBulkOperationJobItemBytes/2))
	}
	for _, invalid := range [][]*mediapb.BulkOperationJobItemResult{items[:portsmedia.MaxBulkOperationJobProgressItems+1], large, {items[0], items[0]}} {
		_, err := media.RecordBulkOperationJobProgress(t.Context(), &mediapb.RecordBulkOperationJobProgressRequest{JobId: job.GetId(), Items: invalid, ProcessedAt: timestamppb.Now()})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid batch of %d results returned %v", len(invalid), err)
		}
	}
	resp, err := media.RecordBulkOperationJobProgress(t.Context(), &mediapb.RecordBulkOperationJobProgressRequest{
		JobId: job.GetId(), Items: items[:portsmedia.MaxBulkOperationJobProgressItems], ProcessedAt: timestamppb.Now(),
	})
	if err != nil || resp.GetJob().GetProcessedItems() != portsmedia.MaxBulkOperationJobProgressItems {
		t.Fatalf("batch at item limit: %v, %v", resp, err)
	}
	longResult := strings.Repeat("é", 32700)
	large = large[:8]
	for i := range large {
		large[i] = progressFixtureResult(uint64(portsmedia.MaxBulkOperationJobProgressItems+i+1), "failed", longResult)
	}
	final, err := media.RecordBulkOperationJobProgress(t.Context(), &mediapb.RecordBulkOperationJobProgressRequest{
		JobId: job.GetId(), Items: large, ProcessedAt: timestamppb.Now(),
		Completion: &mediapb.BulkOperationJobCompletion{CompletedAt: timestamppb.Now()},
	})
	if err != nil || final.GetJob().GetFailedItems() != 8 || final.GetJob().GetProcessedItems() != job.GetTotalItems() {
		t.Fatalf("batch below byte limit: %v, %v", final, err)
	}
	stored, err := media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: job.GetId()})
	if err != nil || len(stored.GetJob().GetItems()) != int(job.GetTotalItems()) || stored.GetJob().GetItems()[len(items)-1].GetResultMessage() != longResult {
		t.Fatalf("did not preserve full result under the byte limit: %v", err)
	}
}

func TestBulkOperationJobProgressSerializesLegacyWritersMySQL(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	jobID := seedBulkJob(t, db, media, 1, true).GetId()
	startProgressFixture(t, media, jobID)
	lock, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	// Hold the job lock during activation. The item is unlocked so a legacy write
	// using a stale view of the progress marker could update it immediately.
	if _, err := lock.ExecContext(t.Context(), "UPDATE bulk_operation_jobs SET transactional_progress = TRUE WHERE id = ?", jobID); err != nil {
		t.Fatal(err)
	}
	legacyReq := &mediapb.UpdateBulkOperationJobItemRequest{JobId: jobID, ResourceKind: "fixture", ResourceId: 1, Status: "failed", ResultMessage: "stale result"}
	result := make(chan error, 1)
	go func() {
		_, err := media.UpdateBulkOperationJobItem(t.Context(), legacyReq)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("legacy write crossed the uncommitted job lock: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	if err := lock.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("legacy write crossed the committed progress marker: %v", err)
	}
	resp, err := media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: jobID})
	if err != nil || len(resp.GetJob().GetItems()) != 1 || resp.GetJob().GetItems()[0].GetStatus() != "pending" {
		t.Fatalf("legacy write changed the item: %v, %v", resp, err)
	}
}

func startProgressFixture(t *testing.T, media mediapb.VmsDatabaseMediaServiceClient, jobID uint64) {
	t.Helper()
	running := "running"
	_, err := media.UpdateBulkOperationJob(t.Context(), &mediapb.UpdateBulkOperationJobRequest{JobId: jobID, Status: &running, StartedAt: timestamppb.Now(), SummaryOnly: true})
	if err != nil {
		t.Fatal(err)
	}
}

func progressFixtureResult(id uint64, status, message string) *mediapb.BulkOperationJobItemResult {
	return &mediapb.BulkOperationJobItemResult{ResourceKind: "fixture", ResourceId: id, Status: status, ResultMessage: message}
}
