// Package pki is VentVigil's private certificate authority: a root that signs
// one issuing certificate, and the issuer that signs everything else.
package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const (
	year = 365 * 24 * time.Hour

	rootLife   = 10 * year
	issuerLife = 5 * year
	leafLife   = year

	// Names the broker's ACL knows.
	backendName = "ventvigil-backend"
	brokerName  = "ventvigil-broker"
)

// User ids the containers run as, so each can read its own key.
const (
	backendUID = 65532
	brokerUID  = 1883
)

type pair struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// Init fills four directories under dir: root (the root key, for this command
// only), backend, broker and crl (the revocation list). It keeps the authority it finds and renews the
// certificates of the backend and the broker.
func Init(dir string, brokerHosts []string) error {
	now := time.Now()
	for _, d := range []string{"root", "backend", "broker"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			return err
		}
	}
	// The broker reads the list but does not own it.
	if err := os.MkdirAll(filepath.Join(dir, "crl"), 0o755); err != nil { //nolint:gosec // the list is public
		return err
	}
	in := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }

	root, err := ensure(in("root", "root"), func(c *x509.Certificate) bool { return now.Before(c.NotAfter) }, func(key *ecdsa.PrivateKey) (*x509.Certificate, error) {
		t := authority("VentVigil root", now, rootLife)
		return create(t, t, &key.PublicKey, key)
	})
	if err != nil {
		return err
	}
	// An issuer must outlive what it signs, and match the root it came from.
	usable := func(c *x509.Certificate) bool {
		return c.CheckSignatureFrom(root.cert) == nil && now.Add(leafLife).Before(c.NotAfter)
	}
	issuer, err := ensure(in("backend", "issuer"), usable, func(key *ecdsa.PrivateKey) (*x509.Certificate, error) {
		t := authority("VentVigil devices", now, issuerLife)
		t.MaxPathLenZero = true // it may sign devices, but no further authorities
		return create(t, root.cert, &key.PublicKey, root.key)
	})
	if err != nil {
		return err
	}

	// The backend fills the list in. Never empty one it wrote.
	crl := in("crl", "crl.pem")
	if _, err := readRevoked(crl, issuer.cert); err != nil {
		if err := writeRevoked(crl, issuer, nil); err != nil {
			return err
		}
	}

	client, err := issue(issuer, leaf(backendName, now, x509.ExtKeyUsageClientAuth))
	if err != nil {
		return err
	}
	// The broker's health check signs in with the broker's own certificate.
	t := leaf(brokerName, now, x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth)
	t.DNSNames = brokerHosts
	broker, err := issue(issuer, t)
	if err != nil {
		return err
	}
	return errors.Join(
		save(in("backend", "client"), client, issuer.cert),
		save(in("broker", "broker"), broker, issuer.cert),
		os.WriteFile(in("backend", "root.crt"), encode(root.cert), 0o600),
		os.WriteFile(in("broker", "root.crt"), encode(root.cert), 0o600),
		own(in("backend"), backendUID),
		own(in("crl"), backendUID),
		own(in("broker"), brokerUID),
	)
}

// Issuer signs device certificates. It implements domain.CertificateIssuer.
type Issuer struct {
	issuer pair
	root   *x509.Certificate
	client tls.Certificate
	crl    string
}

// Load reads the backend directory that Init wrote, and expects crl next to it.
func Load(dir string) (*Issuer, error) {
	issuer, err := load(filepath.Join(dir, "issuer"))
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "root.crt"))
	if err != nil {
		return nil, err
	}
	root, err := decode(b)
	if err != nil {
		return nil, err
	}
	client, err := tls.LoadX509KeyPair(filepath.Join(dir, "client.crt"), filepath.Join(dir, "client.key"))
	if err != nil {
		return nil, err
	}
	return &Issuer{issuer: issuer, root: root, client: client, crl: filepath.Join(filepath.Dir(filepath.Clean(dir)), "crl", "crl.pem")}, nil
}

// TLS is how the backend connects to the broker.
func (i *Issuer) TLS() *tls.Config {
	pool := x509.NewCertPool()
	pool.AddCert(i.root)
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, Certificates: []tls.Certificate{i.client}}
}

// Issue signs the key in a PEM signing request. The subject is always the
// device id, whatever the request asks for.
func (i *Issuer) Issue(id domain.DeviceID, csr []byte) (domain.Certificate, error) {
	block, _ := pem.Decode(csr)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return domain.Certificate{}, fmt.Errorf("%w: not PEM", domain.ErrInvalidCSR)
	}
	req, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return domain.Certificate{}, fmt.Errorf("%w: cannot be parsed", domain.ErrInvalidCSR)
	}
	// The signature proves the device holds the private key.
	if req.CheckSignature() != nil {
		return domain.Certificate{}, fmt.Errorf("%w: bad signature", domain.ErrInvalidCSR)
	}
	key, ok := req.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return domain.Certificate{}, fmt.Errorf("%w: the key must be ECDSA P-256", domain.ErrInvalidCSR)
	}
	cert, err := create(leaf(string(id), time.Now(), x509.ExtKeyUsageClientAuth), i.issuer.cert, key, i.issuer.key)
	if err != nil {
		return domain.Certificate{}, err
	}
	return domain.Certificate{
		Serial: cert.SerialNumber.Text(16), ExpiresAt: cert.NotAfter,
		Chain: string(encode(cert, i.issuer.cert)), Root: string(encode(i.root)),
	}, nil
}

func template(name string, now time.Time, life time.Duration) *x509.Certificate {
	return &x509.Certificate{
		Subject: pkix.Name{CommonName: name},
		// Devices can start with a clock a little behind.
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(life),
		BasicConstraintsValid: true,
	}
}

func authority(name string, now time.Time, life time.Duration) *x509.Certificate {
	t := template(name, now, life)
	t.IsCA, t.KeyUsage = true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign
	return t
}

func leaf(name string, now time.Time, usage ...x509.ExtKeyUsage) *x509.Certificate {
	t := template(name, now, leafLife)
	t.KeyUsage, t.ExtKeyUsage = x509.KeyUsageDigitalSignature, usage
	return t
}

func create(t, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) (*x509.Certificate, error) {
	der, err := x509.CreateCertificate(rand.Reader, t, parent, pub, signer)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

func issue(by pair, t *x509.Certificate) (pair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return pair{}, err
	}
	cert, err := create(t, by.cert, &key.PublicKey, by.key)
	return pair{cert, key}, err
}

// ensure loads the pair at path, or makes one if it is missing or not usable.
// A damaged file is an error, never a reason to start over.
func ensure(path string, usable func(*x509.Certificate) bool, build func(*ecdsa.PrivateKey) (*x509.Certificate, error)) (pair, error) {
	p, err := load(path)
	if err == nil && usable(p.cert) {
		return p, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return pair{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return pair{}, err
	}
	cert, err := build(key)
	if err != nil {
		return pair{}, err
	}
	p = pair{cert, key}
	return p, save(path, p)
}

func load(path string) (pair, error) {
	c, err := tls.LoadX509KeyPair(path+".crt", path+".key")
	if err != nil {
		return pair{}, err
	}
	key, ok := c.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return pair{}, fmt.Errorf("%s.key is not an ECDSA key", path)
	}
	return pair{c.Leaf, key}, nil
}

// save writes the key and the certificate, followed by the rest of its chain.
func save(path string, p pair, chain ...*x509.Certificate) error {
	der, err := x509.MarshalPKCS8PrivateKey(p.key)
	if err != nil {
		return err
	}
	key := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return errors.Join(
		os.WriteFile(path+".key", key, 0o600),
		os.WriteFile(path+".crt", encode(append([]*x509.Certificate{p.cert}, chain...)...), 0o600),
	)
}

func encode(certs ...*x509.Certificate) []byte {
	var out []byte
	for _, c := range certs {
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})...)
	}
	return out
}

func decode(b []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("certificate is not PEM")
	}
	return x509.ParseCertificate(block.Bytes)
}

// own hands a directory to the container that reads it. Only root can, and
// outside a container there is nobody to hand it to.
func own(dir string, uid int) error {
	if os.Getuid() != 0 {
		return nil
	}
	return filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chown(path, uid, uid)
	})
}
