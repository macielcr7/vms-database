package iam

import (
	"errors"
	"strings"
	"time"
)

type ServiceAccount struct {
	ID              uint64
	ClientID        string
	Name            string
	Description     string
	RoleID          uint64
	Status          EntityStatus
	LastUsedAt      time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	HasClientSecret bool
}

type NewServiceAccountParams struct {
	ClientID    string
	Name        string
	Description string
	RoleID      uint64
	Status      string
}

type ServiceAccountUpdatePatch struct {
	Name        *string
	Description *string
	RoleID      *uint64
	Status      *string
}

func NewServiceAccount(params NewServiceAccountParams) (*ServiceAccount, error) {
	item := &ServiceAccount{
		ClientID:    params.ClientID,
		Name:        params.Name,
		Description: params.Description,
		RoleID:      params.RoleID,
		Status:      EntityStatus(params.Status),
	}
	item.Normalize()
	if err := item.Validate(); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *ServiceAccount) Normalize() {
	s.ClientID = strings.TrimSpace(s.ClientID)
	s.Name = strings.TrimSpace(s.Name)
	s.Description = strings.TrimSpace(s.Description)
	s.Status = EntityStatus(strings.ToLower(strings.TrimSpace(string(s.Status))))
	if s.Status == "" {
		s.Status = EntityStatusActive
	}
}

func (s *ServiceAccount) Validate() error {
	if s == nil {
		return errors.New("service account is nil")
	}
	s.Normalize()
	switch {
	case s.ClientID == "":
		return errors.New("client_id is required")
	case len(s.ClientID) > 100:
		return errors.New("client_id must be at most 100 characters")
	case s.Name == "":
		return errors.New("name is required")
	case len(s.Name) > 100:
		return errors.New("name must be at most 100 characters")
	case len(s.Description) > 255:
		return errors.New("description must be at most 255 characters")
	case s.RoleID == 0:
		return errors.New("role_id is required")
	case s.Status != EntityStatusActive && s.Status != EntityStatusInactive:
		return errors.New("status must be active or inactive")
	default:
		return nil
	}
}

func (p *ServiceAccountUpdatePatch) Normalize() {
	if p == nil {
		return
	}
	if p.Name != nil {
		value := strings.TrimSpace(*p.Name)
		p.Name = &value
	}
	if p.Description != nil {
		value := strings.TrimSpace(*p.Description)
		p.Description = &value
	}
	if p.Status != nil {
		value := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &value
	}
}

func (p *ServiceAccountUpdatePatch) Validate() error {
	if p == nil {
		return nil
	}
	switch {
	case p.Name != nil && *p.Name == "":
		return errors.New("name is required")
	case p.Name != nil && len(*p.Name) > 100:
		return errors.New("name must be at most 100 characters")
	case p.Description != nil && len(*p.Description) > 255:
		return errors.New("description must be at most 255 characters")
	case p.RoleID != nil && *p.RoleID == 0:
		return errors.New("role_id is required")
	case p.Status != nil && *p.Status != string(EntityStatusActive) && *p.Status != string(EntityStatusInactive):
		return errors.New("status must be active or inactive")
	default:
		return nil
	}
}
