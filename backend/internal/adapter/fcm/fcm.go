// Package fcm sends alerts to phones through Firebase Cloud Messaging.
package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const (
	baseURL = "https://fcm.googleapis.com"
	scope   = "https://www.googleapis.com/auth/firebase.messaging"
	timeout = 10 * time.Second
)

// Sender implements domain.PushSender.
type Sender struct {
	url    string
	client *http.Client
	encode func(domain.Event) ([]byte, error)
}

// New reads a service-account key as downloaded from the Firebase console.
// encode turns an event into the JSON the app reads.
func New(key string, encode func(domain.Event) ([]byte, error)) (*Sender, error) {
	return newSender(key, baseURL, encode)
}

func newSender(key, base string, encode func(domain.Event) ([]byte, error)) (*Sender, error) {
	var k struct {
		ProjectID    string `json:"project_id"`
		PrivateKeyID string `json:"private_key_id"`
		PrivateKey   string `json:"private_key"`
		ClientEmail  string `json:"client_email"`
		TokenURI     string `json:"token_uri"`
	}
	// The JSON error can quote the key, so it is left out.
	if json.Unmarshal([]byte(key), &k) != nil {
		return nil, errors.New("the Firebase key is not valid JSON")
	}
	if k.ProjectID == "" || k.PrivateKey == "" || k.ClientEmail == "" || k.TokenURI == "" {
		return nil, errors.New("the Firebase key is not a service-account key")
	}
	conf := &jwt.Config{
		Email: k.ClientEmail, PrivateKey: []byte(k.PrivateKey), PrivateKeyID: k.PrivateKeyID,
		Scopes: []string{scope}, TokenURL: k.TokenURI,
	}
	// Fetching an access token uses the client in this context, so it times out too.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Timeout: timeout})
	client := conf.Client(ctx)
	client.Timeout = timeout
	return &Sender{
		url:    base + "/v1/projects/" + url.PathEscape(k.ProjectID) + "/messages:send",
		client: client, encode: encode,
	}, nil
}

type message struct {
	Token   string            `json:"token"`
	Data    map[string]string `json:"data"`
	Android android           `json:"android"`
}

type android struct {
	Priority string `json:"priority"`
	TTL      string `json:"ttl"`
}

func (s *Sender) Send(ctx context.Context, token string, e domain.Event) error {
	event, err := s.encode(e)
	if err != nil {
		return err
	}
	// Android lowers the priority of apps whose urgent messages show nothing,
	// and a cleared alert only takes a notification away.
	priority := "NORMAL"
	if e.Type == domain.EventAlertOpened {
		priority = "HIGH"
	}
	body, err := json.Marshal(map[string]message{"message": {
		Token: token, Data: map[string]string{"event": string(event)},
		Android: android{Priority: priority, TTL: "86400s"},
	}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode == http.StatusNotFound && strings.Contains(string(answer), "UNREGISTERED") {
		return domain.ErrPushTokenGone
	}
	return fmt.Errorf("fcm: %s: %s", resp.Status, answer)
}
