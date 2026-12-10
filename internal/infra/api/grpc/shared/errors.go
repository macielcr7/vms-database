package shared

import (
	"errors"
	"sort"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// InvalidArgument builds a gRPC InvalidArgument error.
//
// If err (or any wrapped error) is a validation.FieldErrors, it attaches a
// google.rpc.BadRequest with FieldViolation entries: {Field, Description}.
func InvalidArgument(err error) error {
	if err == nil {
		return status.Error(codes.InvalidArgument, "invalid argument")
	}

	var fe validation.FieldErrors
	if errors.As(err, &fe) && len(fe) > 0 {
		keys := make([]string, 0, len(fe))
		for k := range fe {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		br := &errdetails.BadRequest{FieldViolations: make([]*errdetails.BadRequest_FieldViolation, 0, len(keys))}
		for _, k := range keys {
			br.FieldViolations = append(br.FieldViolations, &errdetails.BadRequest_FieldViolation{
				Field:       k,
				Description: fe[k],
			})
		}

		st := status.New(codes.InvalidArgument, err.Error())
		if with, detailErr := st.WithDetails(br); detailErr == nil {
			return with.Err()
		}
	}

	return status.Error(codes.InvalidArgument, err.Error())
}
