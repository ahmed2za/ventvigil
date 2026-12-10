package pki

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const dev domain.DeviceID = "vv-a1b2c3d4e5f6"

func setup(t *testing.T) (string, *Issuer) {
	t.Helper()
	dir := t.TempDir()
	if err := Init(dir, []string{"mosquitto"}); err != nil {
		t.Fatal(err)
	}
	i, err := Load(filepath.Join(dir, "backend"))
	if err != nil {
		t.Fatal(err)
	}
	return dir, i
}

func csr(t *testing.T, key crypto.Signer, name string) []byte {
	t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: name}, DNSNames: []string{"mosquitto"},
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})
}

func p256(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func verify(t *testing.T, chain, root []byte, usage x509.ExtKeyUsage, host string) error {
	t.Helper()
	block, rest := pem.Decode(chain)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	roots, middle := x509.NewCertPool(), x509.NewCertPool()
	roots.AppendCertsFromPEM(root)
	middle.AppendCertsFromPEM(rest)
	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, Intermediates: middle, DNSName: host, KeyUsages: []x509.ExtKeyUsage{usage}})
	return err
}

func read(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestIssueIgnoresWhatTheRequestAsksFor(t *testing.T) {
	_, i := setup(t)
	got, err := i.Issue(dev, csr(t, p256(t), backendName))
	if err != nil {
		t.Fatal(err)
	}
	cert, err := decode([]byte(got.Chain))
	if err != nil {
		t.Fatal(err)
	}
	if cert.Subject.CommonName != string(dev) || len(cert.DNSNames) != 0 || cert.IsCA {
		t.Fatalf("subject %s, names %v", cert.Subject, cert.DNSNames)
	}
	if life := time.Until(cert.NotAfter); life > leafLife || life < leafLife-time.Minute {
		t.Errorf("valid for %s", life)
	}
	if err := verify(t, []byte(got.Chain), []byte(got.Root), x509.ExtKeyUsageClientAuth, ""); err != nil {
		t.Errorf("as a client: %v", err)
	}
	if err := verify(t, []byte(got.Chain), []byte(got.Root), x509.ExtKeyUsageServerAuth, ""); err == nil {
		t.Error("a device can pose as a server")
	}
}

func TestIssueRejects(t *testing.T) {
	_, i := setup(t)
	weak, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	forged, _ := pem.Decode(csr(t, p256(t), "x"))
	forged.Bytes[len(forged.Bytes)-1] ^= 1
	for name, req := range map[string][]byte{
		"empty": nil, "not PEM": []byte("hello"),
		"garbage": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: []byte("x")}),
		"RSA":     csr(t, weak, "x"), "P-384": csr(t, p384, "x"), "bad signature": pem.EncodeToMemory(forged),
	} {
		if _, err := i.Issue(dev, req); !errors.Is(err, domain.ErrInvalidCSR) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestInitRenewsServersButKeepsTheAuthority(t *testing.T) {
	dir, first := setup(t)
	old, err := first.Issue(dev, csr(t, p256(t), ""))
	if err != nil {
		t.Fatal(err)
	}
	broker := read(t, dir, "broker", "broker.crt")
	if err := Init(dir, []string{"mosquitto"}); err != nil {
		t.Fatal(err)
	}
	root, renewed := read(t, dir, "broker", "root.crt"), read(t, dir, "broker", "broker.crt")
	if string(renewed) == string(broker) {
		t.Error("broker certificate not renewed")
	}
	if err := verify(t, renewed, root, x509.ExtKeyUsageServerAuth, "mosquitto"); err != nil {
		t.Errorf("broker: %v", err)
	}
	if err := verify(t, []byte(old.Chain), root, x509.ExtKeyUsageClientAuth, ""); err != nil {
		t.Errorf("device enrolled earlier: %v", err)
	}
	if b, err := os.Stat(filepath.Join(dir, "backend", "root.key")); err == nil {
		t.Errorf("the backend holds the root key: %v", b.Name())
	}
}

func TestInitReplacesAnIssuerFromAnotherRoot(t *testing.T) {
	dir, _ := setup(t)
	if err := os.RemoveAll(filepath.Join(dir, "root")); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir, nil); err != nil {
		t.Fatal(err)
	}
	if err := verify(t, read(t, dir, "backend", "client.crt"), read(t, dir, "broker", "root.crt"), x509.ExtKeyUsageClientAuth, ""); err != nil {
		t.Error(err)
	}
}

func TestDamagedFilesAreErrors(t *testing.T) {
	dir, _ := setup(t)
	for _, name := range []string{"client.crt", "root.crt", "issuer.key"} {
		if err := os.WriteFile(filepath.Join(dir, "backend", name), []byte("damaged"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(filepath.Join(dir, "backend")); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	if err := Init(dir, nil); err == nil {
		t.Error("a damaged issuer was replaced without a word")
	}
}
