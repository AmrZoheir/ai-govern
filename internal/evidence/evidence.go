// Package evidence authenticates the exact sandbox payload before replay.
package evidence

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
)

const domain = "aigovern/gate-a/v1:"

type Context struct {
	Manifest string `json:"manifest_sha256"`
	Run      string `json:"run_id"`
	Commit   string `json:"commit_sha"`
	ImageID  string `json:"image_id,omitempty"`
}

func Expected(hash string) Context {
	return Context{hash, os.Getenv("AIGOVERN_RUN_ID"), os.Getenv("GITHUB_SHA"), os.Getenv("AIGOVERN_IMAGE_ID")}
}
func (c Context) Validate() error {
	if c.ImageID != "" {
		b, err := hex.DecodeString(strings.TrimPrefix(c.ImageID, "sha256:"))
		if !strings.HasPrefix(c.ImageID, "sha256:") || err != nil || len(b) != 32 {
			return errors.New("invalid Docker image ID")
		}
	}
	if len(strings.TrimSpace(c.Run)) < 16 || len(c.Manifest) != 64 {
		return errors.New("require manifest SHA-256 and fresh AIGOVERN_RUN_ID (16+ characters)")
	}
	return nil
}

type envelope struct {
	Payload   json.RawMessage `json:"payload"`
	Signature []byte          `json:"signature"`
}

func Generate(dir string) error {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err = os.WriteFile(dir+"/gate-a.key", key.Seed(), 0600); err != nil {
		return err
	}
	return os.WriteFile(dir+"/gate-a.pub", pub, 0644)
}
func LoadKey(path string) (ed25519.PrivateKey, error) {
	seed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("invalid Ed25519 seed")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
func Sign(key ed25519.PrivateKey, payload any) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("missing signing key")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope{raw, ed25519.Sign(key, append([]byte(domain), raw...))})
}
func Verify(pub ed25519.PublicKey, data []byte, want Context) ([]byte, error) {
	if err := want.Validate(); err != nil {
		return nil, err
	}
	var e envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(e)
	if err != nil || !bytes.Equal(bytes.TrimSpace(data), canonical) || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, append([]byte(domain), e.Payload...), e.Signature) {
		return nil, errors.New("invalid or missing Gate A signature")
	}
	var got Context
	if err := json.Unmarshal(e.Payload, &got); err != nil {
		return nil, err
	}
	if got != want {
		return nil, errors.New("signed manifest, run ID, commit or image mismatch")
	}
	return e.Payload, nil
}
func Digest(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
