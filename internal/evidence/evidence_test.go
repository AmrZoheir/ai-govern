package evidence

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "keys")
	if err := Generate(dir); err != nil {
		t.Fatal(err)
	}
	if Generate(dir) == nil {
		t.Fatal("overwrote keys")
	}
	key, err := LoadKey(filepath.Join(dir, "gate-a.key"))
	if err != nil {
		t.Fatal(err)
	}
	pub, err := os.ReadFile(filepath.Join(dir, "gate-a.pub"))
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := Context{strings.Repeat("a", 64), "1234567890abcdef", "commit", ""}
	signed, err := Sign(key, struct {
		Context
		Amount int
	}{ctx, 14500})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Verify(pub, signed, ctx)
	if err != nil {
		t.Fatal(err)
	}
	var e envelope
	if err = json.Unmarshal(signed, &e); err != nil {
		t.Fatal(err)
	}
	e.Signature[0] ^= 1
	forged, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		key  []byte
		data []byte
		want Context
	}{
		{"wrong key", other, signed, ctx}, {"short key", pub[:4], signed, ctx},
		{"unsigned", pub, raw, ctx}, {"forged", pub, forged, ctx},
		{"changed amount", pub, bytes.Replace(signed, []byte("14500"), []byte("14501"), 1), ctx},
		{"truncated", pub, signed[:20], ctx},
		{"manifest", pub, signed, Context{strings.Repeat("b", 64), ctx.Run, ctx.Commit, ""}},
		{"run", pub, signed, Context{ctx.Manifest, "abcdef1234567890", ctx.Commit, ""}},
		{"commit", pub, signed, Context{ctx.Manifest, ctx.Run, "other", ""}},
		{"image", pub, signed, Context{ctx.Manifest, ctx.Run, ctx.Commit, "sha256:" + strings.Repeat("f", 64)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Verify(tc.key, tc.data, tc.want); err == nil {
				t.Fatal("accepted invalid evidence")
			}
		})
	}
}
