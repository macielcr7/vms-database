//go:build integration

package smoke_test

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestBulkOperationJobProgressCostMySQL needs two isolated Database processes so
// the repository counters include only this test's traffic. They can share MySQL.
func TestBulkOperationJobProgressCostMySQL(t *testing.T) {
	metrics := os.Getenv("VMS_DATABASE_SMOKE_BULK_METRICS_URL")
	baselineMetrics := os.Getenv("VMS_DATABASE_SMOKE_BULK_BASELINE_METRICS_URL")
	baselineAddr := os.Getenv("VMS_DATABASE_SMOKE_BULK_BASELINE_GRPC_ADDR")
	if metrics == "" || baselineMetrics == "" || baselineAddr == "" {
		t.Skip("requires isolated Database baseline and candidate with their metrics endpoints")
	}
	db, conn := rpcLimitsFixture(t)
	baseline, err := dial(baselineAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = baseline.Close() })
	for _, count := range []int{32, 512} {
		for _, variant := range []struct {
			name, metrics string
			media         mediapb.VmsDatabaseMediaServiceClient
			batchSize     int
		}{
			{name: "baseline", metrics: baselineMetrics, media: mediapb.NewVmsDatabaseMediaServiceClient(baseline)},
			{name: "batch-25", metrics: metrics, media: mediapb.NewVmsDatabaseMediaServiceClient(conn), batchSize: 25},
			{name: "batch-100", metrics: metrics, media: mediapb.NewVmsDatabaseMediaServiceClient(conn), batchSize: 100},
		} {
			t.Run(fmt.Sprintf("%d/%s", count, variant.name), func(t *testing.T) {
				var elapsed []time.Duration
				var measurements bulkProgressCosts
				for trial := range 6 {
					job := seedBulkJob(t, db, variant.media, count, true)
					startProgressFixture(t, variant.media, job.GetId())
					items := make([]*mediapb.BulkOperationJobItemResult, count)
					for i := range items {
						items[i] = progressFixtureResult(uint64(i+1), "completed", fmt.Sprintf("Agenda #%d criada.", 1000+i))
						if (i+1)%10 == 0 {
							items[i].Status = "failed"
							items[i].ResultMessage = "Não foi possível gravar o vínculo da política de gravação."
						}
					}
					before := bulkProgressSQLCount(t, variant.metrics)
					start := time.Now()
					measurement := runBulkProgressCost(t, variant.media, job.GetId(), items, variant.batchSize)
					measurement.elapsed = time.Since(start)
					measurement.sql = bulkProgressSQLCount(t, variant.metrics) - before
					if trial == 0 {
						continue
					}
					elapsed = append(elapsed, measurement.elapsed)
					measurements = measurement
				}
				slices.Sort(elapsed)
				t.Logf("median of %d runs: %s; %d RPCs; %d repository SQL statements; %d request + response protobuf bytes",
					len(elapsed), elapsed[len(elapsed)/2], measurements.rpcs, measurements.sql, measurements.bytes)
			})
		}
	}
}

type bulkProgressCosts struct {
	elapsed time.Duration
	sql     uint64
	rpcs    int
	bytes   int
}

func runBulkProgressCost(t *testing.T, media mediapb.VmsDatabaseMediaServiceClient, jobID uint64, items []*mediapb.BulkOperationJobItemResult, batchSize int) bulkProgressCosts {
	t.Helper()
	processedAt := timestamppb.Now()
	message := "resultado final"
	var costs bulkProgressCosts
	observe := func(request, response proto.Message) {
		costs.rpcs++
		costs.bytes += proto.Size(request) + proto.Size(response)
	}
	if batchSize == 0 {
		for _, item := range items {
			req := &mediapb.UpdateBulkOperationJobItemRequest{JobId: jobID, ResourceKind: item.GetResourceKind(), ResourceId: item.GetResourceId(), Status: item.GetStatus(), ResultMessage: item.GetResultMessage(), ProcessedAt: processedAt}
			resp, err := media.UpdateBulkOperationJobItem(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			observe(req, resp)
		}
		processed, failed := uint32(len(items)), uint32(len(items)/10)
		succeeded := processed - failed
		partial := "partial"
		req := &mediapb.UpdateBulkOperationJobRequest{JobId: jobID, Status: &partial, StatusMessage: &message, ProcessedItems: &processed, SucceededItems: &succeeded, FailedItems: &failed, CompletedAt: timestamppb.Now(), SummaryOnly: true}
		resp, err := media.UpdateBulkOperationJob(t.Context(), req)
		if err != nil || resp.GetJob().GetProcessedItems() != processed {
			t.Fatalf("legacy completion: %v, %v", resp, err)
		}
		observe(req, resp)
		return costs
	}
	for start := 0; start < len(items); start += batchSize {
		end := min(len(items), start+batchSize)
		req := &mediapb.RecordBulkOperationJobProgressRequest{JobId: jobID, Items: items[start:end], ProcessedAt: processedAt}
		if end == len(items) {
			req.Completion = &mediapb.BulkOperationJobCompletion{StatusMessage: message, CompletedAt: timestamppb.Now()}
		}
		resp, err := media.RecordBulkOperationJobProgress(t.Context(), req)
		if err != nil || resp.GetJob().GetProcessedItems() != uint32(end) || resp.GetJob().GetFailedItems() != uint32(end/10) {
			t.Fatalf("batch %d: %v, %v", start, resp, err)
		}
		observe(req, resp)
	}
	return costs
}

func bulkProgressSQLCount(t *testing.T, addr string) uint64 {
	t.Helper()
	client := http.Client{Timeout: 2 * time.Second}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics HTTP status: %d", resp.StatusCode)
	}
	var total uint64
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		line := lines.Text()
		if !strings.HasPrefix(line, "vms_database_repository_query_seconds_count{") || !strings.Contains(line, `repository="media_bulk_operation_job"`) {
			continue
		}
		count, err := strconv.ParseUint(line[strings.LastIndexByte(line, ' ')+1:], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		total += count
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Fatal("bulk operation job SQL counter absent from the metrics endpoint")
	}
	return total
}
