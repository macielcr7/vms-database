package catalog

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewDvr_DefaultsAndNormalize(t *testing.T) {
	d, err := NewDvr(NewDvrParams{
		Name:         "  My DVR  ",
		IPAddress:    " 127.0.0.1 ",
		Manufacturer: "  Intelbras ",
		Username:     " admin ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Name != "My DVR" {
		t.Fatalf("name=%q", d.Name)
	}
	if d.IPAddress != "127.0.0.1" {
		t.Fatalf("ip=%q", d.IPAddress)
	}
	if d.Manufacturer != DvrManufacturerDahua {
		t.Fatalf("manufacturer=%q", d.Manufacturer)
	}
	if d.Username != "admin" {
		t.Fatalf("username=%q", d.Username)
	}
	if d.Status != "active" {
		t.Fatalf("status=%q want %q", d.Status, "active")
	}
	if d.Port != 37777 {
		t.Fatalf("port=%d want %d", d.Port, 37777)
	}
	if d.MaxChannels != 32 {
		t.Fatalf("max_channels=%d want %d", d.MaxChannels, 32)
	}
}

func TestNewDvr_Validate_FieldErrors(t *testing.T) {
	_, err := NewDvr(NewDvrParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["name"] != "required" {
		t.Fatalf("name=%q want %q", fe["name"], "required")
	}
	if fe["ip_address"] != "required" {
		t.Fatalf("ip_address=%q want %q", fe["ip_address"], "required")
	}
	if fe["manufacturer"] != "required" {
		t.Fatalf("manufacturer=%q want %q", fe["manufacturer"], "required")
	}
	if fe["username"] != "required" {
		t.Fatalf("username=%q want %q", fe["username"], "required")
	}
}

func TestNewDvr_InvalidIP(t *testing.T) {
	_, err := NewDvr(NewDvrParams{
		Name:         "n",
		IPAddress:    "not-an-ip",
		Manufacturer: "dahua",
		Username:     "u",
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["ip_address"] != "ip" {
		t.Fatalf("ip_address=%q want %q", fe["ip_address"], "ip")
	}
}

func TestNewDvr_InvalidManufacturer(t *testing.T) {
	_, err := NewDvr(NewDvrParams{
		Name:         "n",
		IPAddress:    "127.0.0.1",
		Manufacturer: "generic",
		Username:     "u",
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["manufacturer"] != "in" {
		t.Fatalf("manufacturer=%q want %q", fe["manufacturer"], "in")
	}
}
