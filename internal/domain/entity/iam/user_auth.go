package iam

// UserAuth is an internal view used for authentication.
// Never expose PasswordHash outside vms-database.
type UserAuth struct {
	ID                  uint64
	RoleID              uint64
	CondominiumID       uint64
	PasswordHash        string
	Status              EntityStatus
	ForcePasswordChange bool
}
