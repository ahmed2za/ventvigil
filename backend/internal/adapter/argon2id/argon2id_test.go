package argon2id

import (
	"strings"
	"testing"
)

var fast = Hasher{P: Params{Memory: 1024, Time: 1, Threads: 1}}

func TestHashAndVerify(t *testing.T) {
	h, err := fast.Hash("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Fatalf("format: %s", h)
	}
	if ok, err := fast.Verify(h, "correct horse battery"); !ok || err != nil {
		t.Fatal("right password rejected")
	}
	if ok, _ := fast.Verify(h, "wrong"); ok {
		t.Fatal("wrong password accepted")
	}
	h2, _ := fast.Hash("correct horse battery")
	if h == h2 {
		t.Fatal("salt not random")
	}
	// A hash made with other parameters still verifies.
	if ok, err := (Hasher{P: Default}).Verify(h, "correct horse battery"); !ok || err != nil {
		t.Fatal("parameters not read from hash")
	}
}

func TestVerifyMalformed(t *testing.T) {
	h, _ := fast.Hash("pw")
	parts := strings.Split(h, "$")
	for _, bad := range []string{
		"", "plain", "$bcrypt$x$y$z$w",
		strings.Replace(h, "v=19", "v=16", 1),
		strings.Replace(h, "m=1024", "m=99999999", 1),
		strings.Replace(h, "t=1", "t=0", 1),
		strings.Replace(h, "m=1024,t=1,p=1", "junk", 1),
		strings.Join(append(parts[:4:4], "!!", parts[5]), "$"),
		strings.Join(append(parts[:5:5], "!!"), "$"),
	} {
		if _, err := fast.Verify(bad, "pw"); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
