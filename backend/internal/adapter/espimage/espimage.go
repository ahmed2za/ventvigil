// Package espimage checks ESP32 firmware images signed with ESP-IDF's ECDSA
// app signing scheme.
package espimage

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// Verifier implements domain.ImageVerifier.
type Verifier struct{ key *ecdsa.PublicKey }

// New takes the release public key in PEM.
func New(publicKey string) (*Verifier, error) {
	block, _ := pem.Decode([]byte(publicKey))
	if block == nil {
		return nil, errors.New("not PEM")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("not an ECDSA P-256 key")
	}
	return &Verifier{key}, nil
}

const (
	// The signature closes the file: a zero version word, then r and s.
	signatureSize = 4 + 32 + 32

	// esp_app_desc_t follows the image header and the first segment's.
	descOffset  = 24 + 8
	descMagic   = 0xabcd5432
	versionAt   = descOffset + 16
	projectAt   = versionAt + 32
	descEnd     = projectAt + 32
	projectName = "ventvigil"
)

// Verify checks the signature and returns the version inside the image.
func (v *Verifier) Verify(image []byte) (string, error) {
	if len(image) < descEnd+signatureSize {
		return "", fmt.Errorf("%w: too short", domain.ErrInvalidImage)
	}
	body, sig := image[:len(image)-signatureSize], image[len(image)-signatureSize:]
	digest := sha256.Sum256(body)
	r, s := new(big.Int).SetBytes(sig[4:36]), new(big.Int).SetBytes(sig[36:])
	if binary.LittleEndian.Uint32(sig) != 0 || !ecdsa.Verify(v.key, digest[:], r, s) {
		return "", fmt.Errorf("%w: not signed with the release key", domain.ErrInvalidImage)
	}
	if binary.LittleEndian.Uint32(body[descOffset:]) != descMagic || text(body[projectAt:descEnd]) != projectName {
		return "", fmt.Errorf("%w: not VentVigil firmware", domain.ErrInvalidImage)
	}
	return text(body[versionAt:projectAt]), nil
}

func text(b []byte) string {
	s, _, _ := bytes.Cut(b, []byte{0})
	return string(s)
}
