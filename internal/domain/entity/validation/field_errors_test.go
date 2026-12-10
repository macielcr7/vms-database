package validation

import (
	"testing"

	"github.com/asaskevich/govalidator"
)

func TestSnakeCase(t *testing.T) {
	cases := map[string]string{
		"IPAddress":    "ip_address",
		"MaxChannels":  "max_channels",
		"ID":           "id",
		"UserID":       "user_id",
		"RefreshToken": "refresh_token",
		"":             "",
	}
	for in, want := range cases {
		if got := SnakeCase(in); got != want {
			t.Fatalf("SnakeCase(%q)=%q want %q", in, got, want)
		}
	}
}

func TestToFieldErrors_Single(t *testing.T) {
	fe := ToFieldErrors(govalidator.Error{Name: "IPAddress", Validator: "ip"})
	if fe["ip_address"] != "ip" {
		t.Fatalf("field error not converted: %#v", fe)
	}
}
