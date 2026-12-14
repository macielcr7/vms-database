package iam

import (
	"strings"
	"time"

	"github.com/asaskevich/govalidator"
	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

type User struct {
	ID                  uint64
	Username            string
	Email               string
	FullName            string
	RoleID              uint64
	CondominiumID       uint64
	Department          string
	Phone               string
	AvatarURL           string
	Status              EntityStatus
	LastLogin           time.Time
	PasswordChangedAt   time.Time
	AuthGeneration      uint64
	ForcePasswordChange bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type NewUserParams struct {
	Username            string
	Email               string
	Password            string
	FullName            string
	RoleID              uint64
	CondominiumID       uint64
	Department          string
	Phone               string
	AvatarURL           string
	Status              string
	ForcePasswordChange bool
}

func NewUser(p NewUserParams) (User, error) {
	u := User{
		Username:            p.Username,
		Email:               p.Email,
		FullName:            p.FullName,
		RoleID:              p.RoleID,
		CondominiumID:       p.CondominiumID,
		Department:          p.Department,
		Phone:               p.Phone,
		AvatarURL:           p.AvatarURL,
		Status:              EntityStatus(p.Status),
		ForcePasswordChange: p.ForcePasswordChange,
	}
	u.Normalize()

	if err := validateNewUser(u, p.Password); err != nil {
		return User{}, err
	}
	return u, nil
}

func (u *User) Normalize() {
	u.Username = strings.TrimSpace(u.Username)
	u.Email = strings.TrimSpace(u.Email)
	u.FullName = strings.TrimSpace(u.FullName)
	u.Department = strings.TrimSpace(u.Department)
	u.Phone = strings.TrimSpace(u.Phone)
	u.AvatarURL = strings.TrimSpace(u.AvatarURL)
	u.Status = EntityStatus(strings.ToLower(strings.TrimSpace(string(u.Status))))

	if u.Status == "" {
		u.Status = EntityStatusActive
	}
}

func validateNewUser(u User, password string) error {
	type userValidation struct {
		Username   string `valid:"required,stringlength(1|50)"`
		Email      string `valid:"required,email,stringlength(1|100)"`
		Password   string `valid:"required"`
		FullName   string `valid:"required,stringlength(1|100)"`
		RoleID     uint64 `valid:"required"`
		Department string `valid:"stringlength(0|100)"`
		Phone      string `valid:"stringlength(0|20)"`
		AvatarURL  string `valid:"stringlength(0|255)"`
		Status     string `valid:"in(active|inactive)"`
	}

	v := userValidation{
		Username:   u.Username,
		Email:      u.Email,
		Password:   strings.TrimSpace(password), // Validate like login, preserving the original password for hashing.
		FullName:   u.FullName,
		RoleID:     u.RoleID,
		Department: u.Department,
		Phone:      u.Phone,
		AvatarURL:  u.AvatarURL,
		Status:     string(u.Status),
	}

	ok, err := govalidator.ValidateStruct(v)
	if ok && err == nil {
		return nil
	}
	return validation.ToFieldErrors(err)
}

type UserUpdatePatch struct {
	Username            *string
	Email               *string
	Password            *string
	FullName            *string
	RoleID              *uint64
	CondominiumID       *uint64
	Department          *string
	Phone               *string
	AvatarURL           *string
	Status              *string
	ForcePasswordChange *bool
}

func (p *UserUpdatePatch) Normalize() {
	if p.Username != nil {
		v := strings.TrimSpace(*p.Username)
		p.Username = &v
	}
	if p.Email != nil {
		v := strings.TrimSpace(*p.Email)
		p.Email = &v
	}
	if p.FullName != nil {
		v := strings.TrimSpace(*p.FullName)
		p.FullName = &v
	}
	if p.Department != nil {
		v := strings.TrimSpace(*p.Department)
		p.Department = &v
	}
	if p.Phone != nil {
		v := strings.TrimSpace(*p.Phone)
		p.Phone = &v
	}
	if p.AvatarURL != nil {
		v := strings.TrimSpace(*p.AvatarURL)
		p.AvatarURL = &v
	}
	if p.Status != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Status))
		p.Status = &v
	}

	// Password is intentionally not trimmed (passwords may be space-sensitive).
}

func (p UserUpdatePatch) Validate() error {
	fe := validation.FieldErrors{}

	if p.Username != nil {
		type v struct {
			Username string `valid:"required,stringlength(1|50)"`
		}
		ok, err := govalidator.ValidateStruct(v{Username: *p.Username})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Email != nil {
		type v struct {
			Email string `valid:"required,email,stringlength(1|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Email: *p.Email})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Password != nil {
		type v struct {
			Password string `valid:"required"`
		}
		ok, err := govalidator.ValidateStruct(v{Password: strings.TrimSpace(*p.Password)})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.FullName != nil {
		type v struct {
			FullName string `valid:"required,stringlength(1|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{FullName: *p.FullName})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.RoleID != nil {
		type v struct {
			RoleID uint64 `valid:"required"`
		}
		ok, err := govalidator.ValidateStruct(v{RoleID: *p.RoleID})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.CondominiumID != nil && *p.CondominiumID == 0 {
		fe["condominium_id"] = "required"
	}
	if p.Department != nil {
		type v struct {
			Department string `valid:"stringlength(0|100)"`
		}
		ok, err := govalidator.ValidateStruct(v{Department: *p.Department})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Phone != nil {
		type v struct {
			Phone string `valid:"stringlength(0|20)"`
		}
		ok, err := govalidator.ValidateStruct(v{Phone: *p.Phone})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.AvatarURL != nil {
		type v struct {
			AvatarURL string `valid:"stringlength(0|255)"`
		}
		ok, err := govalidator.ValidateStruct(v{AvatarURL: *p.AvatarURL})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}
	if p.Status != nil {
		type v struct {
			Status string `valid:"required,in(active|inactive)"`
		}
		ok, err := govalidator.ValidateStruct(v{Status: *p.Status})
		if !ok || err != nil {
			fe.Merge(validation.ToFieldErrors(err))
		}
	}

	if len(fe) > 0 {
		return fe
	}
	return nil
}
