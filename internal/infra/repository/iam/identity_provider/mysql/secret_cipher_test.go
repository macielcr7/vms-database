package mysql

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

func TestSecretCipherAuthenticatesProviderAndReadsOldKey(t *testing.T) {
	oldKey := randomCipherKey(t)
	newKey := randomCipherKey(t)
	oldCipher, err := NewSecretCipher("old", fmt.Sprintf(`{"old":%q}`, oldKey))
	if err != nil {
		t.Fatal(err)
	}
	rotatedCipher, err := NewSecretCipher("new", fmt.Sprintf(`{"old":%q,"new":%q}`, oldKey, newKey))
	if err != nil {
		t.Fatal(err)
	}

	oldValue, err := oldCipher.encrypt("provider", "example client credential")
	if err != nil {
		t.Fatal(err)
	}
	otherValue, err := oldCipher.encrypt("provider", "example client credential")
	if err != nil {
		t.Fatal(err)
	}
	if oldValue == otherValue || oldValue == "example client credential" {
		t.Fatalf("expected randomized ciphertext")
	}
	value, err := rotatedCipher.decrypt("provider", oldValue, "old")
	if err != nil || value != "example client credential" {
		t.Fatalf("old key did not decrypt value: %v", err)
	}
	sealed, err := base64.RawStdEncoding.DecodeString(oldValue[len(secretEnvelopeVersion):])
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 1
	for _, test := range []struct {
		name, provider, value, keyID string
	}{
		{"wrong provider", "another", oldValue, "old"},
		{"wrong key", "provider", oldValue, "new"},
		{"missing key", "provider", oldValue, "unknown"},
		{"tampered value", "provider", secretEnvelopeVersion + base64.RawStdEncoding.EncodeToString(sealed), "old"},
		{"short value", "provider", secretEnvelopeVersion + "AAAA", "old"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := rotatedCipher.decrypt(test.provider, test.value, test.keyID); !errors.Is(err, portsiam.ErrIdentityProviderSecretUnavailable) {
				t.Fatalf("unexpected decryption error: %v", err)
			}
		})
	}
}

func TestSecretCipherAllowsLegacyReadAndRequiresKeyForWrite(t *testing.T) {
	secrets, err := NewSecretCipher("", "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := secrets.decrypt("provider", "v1:legacy value", ""); err != nil || got != "v1:legacy value" {
		t.Fatalf("legacy read failed: %v", err)
	}
	if _, err := secrets.encrypt("provider", "example client credential"); !errors.Is(err, portsiam.ErrIdentityProviderSecretUnavailable) {
		t.Fatalf("unexpected encryption error: %v", err)
	}
	for _, config := range []struct{ active, keys string }{
		{"unknown", `{}`}, {"active", `{"active":"short"}`}, {"", `{"active":"short"}`}, {"active", `[]`},
	} {
		if _, err := NewSecretCipher(config.active, config.keys); err == nil {
			t.Fatalf("accepted invalid key configuration")
		}
	}
}

func randomCipherKey(t *testing.T) string {
	t.Helper()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(key[:])
}
