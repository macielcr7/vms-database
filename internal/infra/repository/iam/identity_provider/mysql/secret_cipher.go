package mysql

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

const secretEnvelopeVersion = "v1:"

var secretKeyIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// SecretCipher encrypts client secrets with the active key and can read older keys.
type SecretCipher struct {
	activeKeyID string
	keys        map[string]cipher.AEAD
}

// NewSecretCipher loads AES-256 keys from a JSON object of key IDs and base64 values.
func NewSecretCipher(activeKeyID, keysJSON string) (SecretCipher, error) {
	activeKeyID = strings.TrimSpace(activeKeyID)
	keysJSON = strings.TrimSpace(keysJSON)
	var encodedKeys map[string]string
	if keysJSON != "" && (json.Unmarshal([]byte(keysJSON), &encodedKeys) != nil || encodedKeys == nil) {
		return SecretCipher{}, errors.New("SSO_CLIENT_SECRET_KEYS must be a JSON object of base64 keys")
	}
	if activeKeyID == "" && len(encodedKeys) == 0 {
		return SecretCipher{}, nil
	}
	if !secretKeyIDPattern.MatchString(activeKeyID) {
		return SecretCipher{}, errors.New("SSO_CLIENT_SECRET_ACTIVE_KEY_ID must be a valid key ID")
	}
	keys := make(map[string]cipher.AEAD, len(encodedKeys))
	for id, encodedKey := range encodedKeys {
		if !secretKeyIDPattern.MatchString(id) {
			return SecretCipher{}, errors.New("SSO_CLIENT_SECRET_KEYS contains an invalid key ID")
		}
		key, err := base64.StdEncoding.Strict().DecodeString(encodedKey)
		if err != nil || len(key) != 32 {
			return SecretCipher{}, errors.New("SSO_CLIENT_SECRET_KEYS values must contain 32 bytes encoded in base64")
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return SecretCipher{}, err
		}
		keys[id], err = cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return SecretCipher{}, err
		}
	}
	if _, ok := keys[activeKeyID]; !ok {
		return SecretCipher{}, errors.New("SSO_CLIENT_SECRET_ACTIVE_KEY_ID must reference SSO_CLIENT_SECRET_KEYS")
	}
	return SecretCipher{activeKeyID: activeKeyID, keys: keys}, nil
}

func (c SecretCipher) encrypt(providerKey, secret string) (string, error) {
	key := c.keys[c.activeKeyID]
	if key == nil {
		return "", portsiam.ErrIdentityProviderSecretUnavailable
	}
	sealed := key.Seal(nil, nil, []byte(secret), secretAssociatedData(providerKey, c.activeKeyID))
	return secretEnvelopeVersion + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (c SecretCipher) decrypt(providerKey, stored, keyID string) (string, error) {
	if keyID == "" {
		return stored, nil
	}
	key := c.keys[keyID]
	if key == nil {
		return "", portsiam.ErrIdentityProviderSecretUnavailable
	}
	encoded, ok := strings.CutPrefix(stored, secretEnvelopeVersion)
	if !ok {
		return "", portsiam.ErrIdentityProviderSecretUnavailable
	}
	sealed, err := base64.RawStdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return "", portsiam.ErrIdentityProviderSecretUnavailable
	}
	plaintext, err := key.Open(nil, nil, sealed, secretAssociatedData(providerKey, keyID))
	if err != nil {
		return "", portsiam.ErrIdentityProviderSecretUnavailable
	}
	return string(plaintext), nil
}

func secretAssociatedData(providerKey, keyID string) []byte {
	return []byte("identity_providers.client_secret\x00" + secretEnvelopeVersion + "\x00" + keyID + "\x00" + providerKey)
}
