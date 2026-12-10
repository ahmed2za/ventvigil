package fcm

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// google stands in for both the token endpoint and FCM.
func google(t *testing.T, status int, answer string) (*Sender, *http.Request, *string) {
	t.Helper()
	var got http.Request
	var body string
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"access","token_type":"Bearer","expires_in":3600}`))
	})
	mux.HandleFunc("POST /v1/projects/home/messages:send", func(w http.ResponseWriter, r *http.Request) {
		got = *r
		var raw json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&raw)
		body = string(raw)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	})
	s, err := newSender(serviceAccount(t, srv.URL+"/token"), srv.URL, func(e domain.Event) ([]byte, error) {
		return []byte(`{"type":"` + string(e.Type) + `"}`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, &got, &body
}

func serviceAccount(t *testing.T, tokenURL string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]string{
		"project_id": "home", "client_email": "push@home.test", "token_uri": tokenURL,
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSend(t *testing.T) {
	for typ, priority := range map[domain.EventType]string{domain.EventAlertOpened: "HIGH", domain.EventAlertCleared: "NORMAL"} {
		s, req, body := google(t, 200, `{}`)
		if err := s.Send(context.Background(), "phone", domain.Event{Type: typ}); err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer access" {
			t.Errorf("authorization %q", got)
		}
		want := `{"message":{"token":"phone","data":{"event":"{\"type\":\"` + string(typ) + `\"}"},"android":{"priority":"` + priority + `","ttl":"86400s"}}}`
		if *body != want {
			t.Errorf("body\n got %s\nwant %s", *body, want)
		}
	}
}

func TestSendErrors(t *testing.T) {
	ctx := context.Background()
	s, _, _ := google(t, 404, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`)
	if err := s.Send(ctx, "phone", domain.Event{}); !errors.Is(err, domain.ErrPushTokenGone) {
		t.Errorf("removed app: %v", err)
	}
	// A 404 for any other reason must not cost the phone its registration.
	s, _, _ = google(t, 404, `no such project`)
	if err := s.Send(ctx, "phone", domain.Event{}); err == nil || errors.Is(err, domain.ErrPushTokenGone) {
		t.Errorf("wrong project: %v", err)
	}
	s.url = "http://127.0.0.1:1"
	if err := s.Send(ctx, "phone", domain.Event{}); err == nil {
		t.Error("unreachable service reported success")
	}
	s.encode = func(domain.Event) ([]byte, error) { return nil, errors.New("boom") }
	if err := s.Send(ctx, "phone", domain.Event{}); err == nil || err.Error() != "boom" {
		t.Errorf("encode error: %v", err)
	}
}

func TestNewRejectsBadKeys(t *testing.T) {
	for _, key := range []string{`secret`, `{}`, `{"project_info":{"project_id":"home"}}`} {
		if _, err := New(key, nil); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", key, err)
		}
	}
	if _, err := New(serviceAccount(t, "https://example.test/token"), nil); err != nil {
		t.Error(err)
	}
}
