package espimage

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"testing"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

func keyPair(t *testing.T, curve elliptic.Curve) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func image(t *testing.T, key *ecdsa.PrivateKey, version, project string) []byte {
	t.Helper()
	body := make([]byte, 512)
	binary.LittleEndian.PutUint32(body[descOffset:], descMagic)
	copy(body[versionAt:], version)
	copy(body[projectAt:], project)
	digest := sha256.Sum256(body)
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, signatureSize)
	r.FillBytes(sig[4:36])
	s.FillBytes(sig[36:])
	return append(body, sig...)
}

func TestVerify(t *testing.T) {
	key, public := keyPair(t, elliptic.P256())
	other, _ := keyPair(t, elliptic.P256())
	v, err := New(public)
	if err != nil {
		t.Fatal(err)
	}
	if version, err := v.Verify(image(t, key, "1.2.3", projectName)); err != nil || version != "1.2.3" {
		t.Fatalf("%q %v", version, err)
	}
	changed := image(t, key, "1.2.3", projectName)
	changed[versionAt] = '2'
	newer := image(t, key, "1.2.3", projectName)
	newer[len(newer)-signatureSize] = 2
	for name, b := range map[string][]byte{
		"empty":                 nil,
		"short":                 make([]byte, 100),
		"unsigned":              make([]byte, 1000),
		"changed after signing": changed,
		"another scheme":        newer,
		"another key":           image(t, other, "1.2.3", projectName),
		"another project":       image(t, key, "1.2.3", "toaster"),
	} {
		if _, err := v.Verify(b); !errors.Is(err, domain.ErrInvalidImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNewRejectsBadKeys(t *testing.T) {
	_, p384 := keyPair(t, elliptic.P384())
	for _, k := range []string{"", "hello", p384, "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"} {
		if _, err := New(k); err == nil {
			t.Errorf("accepted %q", k)
		}
	}
}
