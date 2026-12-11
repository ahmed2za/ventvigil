package httpapi

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// maxImage is the size of one app partition on the device.
const maxImage = 1700 << 10

type releaseJSON struct {
	Version    string    `json:"version"`
	SHA256     string    `json:"sha256"`
	Size       int       `json:"size"`
	UploadedAt time.Time `json:"uploaded_at"`
}

func toRelease(r domain.Release) releaseJSON {
	return releaseJSON{r.Version, r.SHA256, r.Size, r.UploadedAt}
}

type rolloutDeviceJSON struct {
	Device  domain.DeviceID `json:"device"`
	Outcome domain.Outcome  `json:"outcome"`
}

type rolloutJSON struct {
	Version   string              `json:"version"`
	Percent   int                 `json:"percent"`
	Budget    int                 `json:"budget"`
	State     domain.RolloutState `json:"state"`
	StartedAt time.Time           `json:"started_at"`
	Devices   []rolloutDeviceJSON `json:"devices"`
}

func (a api) sendRollout(w http.ResponseWriter, status int, r domain.Rollout, err error) {
	if err != nil {
		a.fail(w, err)
		return
	}
	out := rolloutJSON{r.Version, r.Percent, r.Budget, r.State, r.StartedAt, []rolloutDeviceJSON{}}
	for _, d := range r.Devices {
		out.Devices = append(out.Devices, rolloutDeviceJSON{d.Device, d.Outcome})
	}
	writeJSON(w, status, out)
}

func (a api) uploadFirmware(w http.ResponseWriter, r *http.Request, _ string) {
	image, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, 400, "cannot read the image, or it is too large")
		return
	}
	rel, err := a.Updates.Upload(r.Context(), image)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 201, toRelease(rel))
}

func (a api) listFirmware(w http.ResponseWriter, r *http.Request, _ string) {
	all, err := a.Updates.Releases(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	out := []releaseJSON{}
	for _, rel := range all {
		out = append(out, toRelease(rel))
	}
	writeJSON(w, 200, map[string]any{"releases": out})
}

func (a api) rollout(w http.ResponseWriter, r *http.Request, _ string) {
	o, err := a.Updates.Rollout(r.Context())
	a.sendRollout(w, 200, o, err)
}

func (a api) startRollout(w http.ResponseWriter, r *http.Request, _ string) {
	var body struct {
		Version string `json:"version"`
		Budget  int    `json:"budget"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	o, err := a.Updates.Start(r.Context(), body.Version, body.Budget)
	a.sendRollout(w, 201, o, err)
}

func (a api) advanceRollout(w http.ResponseWriter, r *http.Request, _ string) {
	o, err := a.Updates.Advance(r.Context())
	a.sendRollout(w, 200, o, err)
}

func (a api) haltRollout(w http.ResponseWriter, r *http.Request, _ string) {
	o, err := a.Updates.Halt(r.Context())
	a.sendRollout(w, 200, o, err)
}

// offer and firmware are called by devices, which have no session. Neither
// gives a secret away, and a device installs only what is signed and newer.
func (a api) offer(w http.ResponseWriter, r *http.Request) {
	rel, err := a.Updates.Offer(r.Context(), r.PathValue("id"))
	if errors.Is(err, domain.ErrNotFound) {
		w.WriteHeader(204)
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"version": rel.Version, "path": firmwarePath + "/" + rel.SHA256})
}

func (a api) firmware(w http.ResponseWriter, r *http.Request) {
	image, err := a.Updates.Image(r.Context(), r.PathValue("sha256"))
	if err != nil {
		a.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(image))
}
