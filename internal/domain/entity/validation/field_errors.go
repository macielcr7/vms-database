package validation

import (
	"fmt"
	"sort"
	"strings"

	"github.com/asaskevich/govalidator"
)

// FieldErrors represents validation errors by field.
// Value is a short code, usually the govalidator validator name (e.g. "required", "ip", "range", "in").
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	if len(e) == 0 {
		return "validation error"
	}
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, e[k]))
	}
	return "validation error: " + strings.Join(parts, ", ")
}

func (e FieldErrors) Merge(other FieldErrors) {
	if len(other) == 0 {
		return
	}
	for k, v := range other {
		if _, exists := e[k]; !exists {
			e[k] = v
		}
	}
}

// ToFieldErrors converts errors returned by govalidator.ValidateStruct into FieldErrors.
// When the input is not a known govalidator error, it returns a generic error keyed by "_".
func ToFieldErrors(err error) FieldErrors {
	if err == nil {
		return nil
	}

	switch e := err.(type) {
	case govalidator.Error:
		return FieldErrors{SnakeCase(e.Name): validatorOrInvalid(e.Validator)}
	case govalidator.Errors:
		out := FieldErrors{}
		for _, item := range e {
			ge, ok := item.(govalidator.Error)
			if !ok {
				out["_"] = "invalid"
				continue
			}
			out[SnakeCase(ge.Name)] = validatorOrInvalid(ge.Validator)
		}
		if len(out) == 0 {
			out["_"] = "invalid"
		}
		return out
	default:
		return FieldErrors{"_": "invalid"}
	}
}

func validatorOrInvalid(v string) string {
	if strings.TrimSpace(v) == "" {
		return "invalid"
	}
	return v
}

// SnakeCase converts a Go struct field name to snake_case.
// Examples: "IPAddress" -> "ip_address", "MaxChannels" -> "max_channels".
func SnakeCase(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(s) + 8)
	lastUnderscore := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		isUpper := c >= 'A' && c <= 'Z'

		if isUpper {
			// Add underscore when transitioning:
			// - lower -> upper (e.g. "MaxChannels" => "max_channels")
			// - upper -> upper+lower (e.g. "IPAddress" => "ip_address")
			if i > 0 {
				prev := s[i-1]
				prevIsUpper := prev >= 'A' && prev <= 'Z'
				prevIsLower := prev >= 'a' && prev <= 'z'
				nextIsLower := false
				if i+1 < len(s) {
					next := s[i+1]
					nextIsLower = next >= 'a' && next <= 'z'
				}
				if prevIsLower || (prevIsUpper && nextIsLower) {
					b.WriteByte('_')
					lastUnderscore = true
				}
			}
			b.WriteByte(c + ('a' - 'A'))
			lastUnderscore = false
			continue
		}

		// Normalize spaces/dashes to underscore to be safe.
		if c == ' ' || c == '-' {
			if b.Len() > 0 && !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}

		b.WriteByte(c)
		lastUnderscore = c == '_'
	}

	return b.String()
}
