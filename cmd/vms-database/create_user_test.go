package main

import (
	"strings"
	"testing"
)

func TestReadProvisionPassword(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "spaces and Windows newline", input: " keep spaces \r\n", want: " keep spaces "},
		{name: "password without newline", input: "temporary", want: "temporary"},
		{name: "bcrypt size limit", input: strings.Repeat("x", 72) + "\r\n", want: strings.Repeat("x", 72)},
		{name: "over limit", input: strings.Repeat("x", 73)},
		{name: "multiple lines", input: "one\ntwo\n"},
		{name: "empty line", input: "\r\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readProvisionPassword(strings.NewReader(tt.input))
			if tt.want == "" {
				if err == nil {
					t.Fatal("expected invalid input to be rejected")
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatal("expected the supplied password bytes")
			}
		})
	}
}
