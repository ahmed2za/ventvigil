package pki

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"slices"
	"time"
)

// PublishRevoked replaces the list of revoked certificates the broker loads.
// It leaves the file alone if nothing changed, because a change restarts the
// broker.
func (i *Issuer) PublishRevoked(serials []string) error {
	want := slices.Sorted(slices.Values(serials))
	if have, err := readRevoked(i.crl, i.issuer.cert); err == nil && slices.Equal(have, want) {
		return nil
	}
	return writeRevoked(i.crl, i.issuer, want)
}

func readRevoked(path string, issuer *x509.Certificate) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("revocation list is not PEM")
	}
	list, err := x509.ParseRevocationList(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err := list.CheckSignatureFrom(issuer); err != nil {
		return nil, err
	}
	var serials []string
	for _, e := range list.RevokedCertificateEntries {
		serials = append(serials, e.SerialNumber.Text(16))
	}
	slices.Sort(serials)
	return serials, nil
}

func writeRevoked(path string, issuer pair, serials []string) error {
	now := time.Now()
	list := &x509.RevocationList{
		Number:     big.NewInt(now.UnixNano()),
		ThisUpdate: now.Add(-5 * time.Minute),
		// The broker turns everyone away once the list is out of date, and it
		// reads this file directly, so the list lasts as long as its issuer.
		NextUpdate: issuer.cert.NotAfter,
	}
	for _, s := range serials {
		n, ok := new(big.Int).SetString(s, 16)
		if !ok {
			return fmt.Errorf("bad certificate serial %q", s)
		}
		list.RevokedCertificateEntries = append(list.RevokedCertificateEntries,
			x509.RevocationListEntry{SerialNumber: n, RevocationTime: now})
	}
	der, err := x509.CreateRevocationList(rand.Reader, list, issuer.cert, issuer.key)
	if err != nil {
		return err
	}
	// Renamed into place, so the broker never reads half a list.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der}), 0o644); err != nil { //nolint:gosec // the list is public
		return err
	}
	return os.Rename(tmp, path)
}
