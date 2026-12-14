package idempotency

import "errors"

// ErrExecutionNotOwned indicates the reservation can no longer commit an effect.
var ErrExecutionNotOwned = errors.New("idempotency execution is not owned")

// ServiceAccountSecretIssued names the marker in a committed issuance receipt.
const ServiceAccountSecretIssued = "__service_account_secret_issued"

// ExecutionRef identifies an owned idempotency reservation.
type ExecutionRef struct {
	Scope      string
	Key        string
	OwnerToken string
}
