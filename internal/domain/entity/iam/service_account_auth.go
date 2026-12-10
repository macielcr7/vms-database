package iam

type ServiceAccountAuth struct {
	ID               uint64
	ClientID         string
	RoleID           uint64
	ClientSecretHash string
	Status           EntityStatus
}
