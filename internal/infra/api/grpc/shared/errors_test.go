package shared

import (
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestInvalidArgument_AttachesFieldViolations(t *testing.T) {
	err := InvalidArgument(validation.FieldErrors{"ip_address": "ip", "name": "required"})
	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected status error")
	}
	if st.Code() != codes.InvalidArgument {
		t.Fatalf("code=%v want %v", st.Code(), codes.InvalidArgument)
	}

	var got *errdetails.BadRequest
	for _, d := range st.Details() {
		if br, ok := d.(*errdetails.BadRequest); ok {
			got = br
			break
		}
	}
	if got == nil {
		t.Fatalf("expected BadRequest details")
	}
	if len(got.FieldViolations) != 2 {
		t.Fatalf("violations=%d want %d", len(got.FieldViolations), 2)
	}
}
