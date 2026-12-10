package pki

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRevocationList(t *testing.T) {
	dir, i := setup(t)
	path := filepath.Join(dir, "crl", "crl.pem")
	list := func() []string {
		t.Helper()
		got, err := readRevoked(path, i.issuer.cert)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := list(); len(got) != 0 {
		t.Fatalf("a new list holds %v", got)
	}
	cert, err := i.Issue(dev, csr(t, p256(t), ""))
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(slices.Values([]string{cert.Serial, "ab"}))
	if err := i.PublishRevoked([]string{cert.Serial, "ab"}); err != nil {
		t.Fatal(err)
	}
	if got := list(); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	before := read(t, path)
	if err := i.PublishRevoked([]string{"ab", cert.Serial}); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir, nil); err != nil {
		t.Fatal(err)
	}
	if string(read(t, path)) != string(before) {
		t.Error("the file changed although the list did not")
	}

	if err := i.PublishRevoked([]string{"not hex"}); err == nil {
		t.Error("bad serial accepted")
	}
	for name, content := range map[string]string{"text": "x", "wrong PEM": "-----BEGIN X509 CRL-----\nAAAA\n-----END X509 CRL-----\n"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := i.PublishRevoked(want); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := list(); !slices.Equal(got, want) {
			t.Errorf("%s: %v", name, got)
		}
	}

	_, other := setup(t)
	other.crl = path
	if err := other.PublishRevoked(want); err != nil {
		t.Fatal(err)
	}
	if _, err := readRevoked(path, i.issuer.cert); err == nil {
		t.Error("accepted a list from another authority")
	}
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := i.PublishRevoked(nil); err == nil {
		t.Error("no error without the directory")
	}
}
