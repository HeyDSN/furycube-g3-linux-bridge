package main

import (
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"
)

//go:embed ui/*
var guiAssets embed.FS

const heartbeatTimeout = 10 * time.Second

type guiStatus struct {
	Connected  bool   `json:"connected"`
	Connection string `json:"connection"`
	Battery    *byte  `json:"battery"`
	NeedsAuth  bool   `json:"needsAuth,omitempty"`
	Elevating  bool   `json:"elevating,omitempty"`
	CanElevate bool   `json:"canElevate,omitempty"`
	AuthError  string `json:"authError,omitempty"`
}

func (h *hub) guiStatus() guiStatus {
	h.mu.Lock()
	status := h.guiStatusLocked()
	permDenied := h.permDenied
	authStatusFn := h.authStatusFn
	h.mu.Unlock()

	if permDenied && !status.Connected {
		status.NeedsAuth = true
	}
	if authStatusFn != nil {
		status.Elevating, status.CanElevate, status.AuthError = authStatusFn()
	}
	return status
}

func (h *hub) guiStatusLocked() guiStatus {
	if h.dev == nil {
		return guiStatus{}
	}
	if h.dev.conn == connWired {
		return guiStatus{Connected: true, Connection: "USB"}
	}
	status := guiStatus{Connection: "2.4 GHz"}
	if len(h.status) == 6 && time.Since(h.seen) <= heartbeatTimeout {
		status.Connected = true
		if level := h.status[5]; level <= 100 {
			status.Battery = &level
		}
	}
	return status
}

type dpiStage struct {
	Value   int    `json:"value"`
	Enabled bool   `json:"enabled"`
	Color   string `json:"color"`
}

type dpiSettings struct {
	Stages        []dpiStage `json:"stages"`
	Active        int        `json:"active"`
	RippleControl bool       `json:"rippleControl"`
	AngleSnapping bool       `json:"angleSnapping"`
	MotionSync    bool       `json:"motionSync"`
}

func (s dpiSettings) report() ([]byte, error) {
	if len(s.Stages) != 6 || s.Active < 1 || s.Active > len(s.Stages) {
		return nil, errors.New("Choose an active stage from the six DPI stages.")
	}
	if !s.Stages[s.Active-1].Enabled {
		return nil, errors.New("Enable the active DPI stage.")
	}
	pkt := make([]byte, 56)
	pkt[0], pkt[1], pkt[2] = 0x04, 0x38, 0x01
	if s.RippleControl {
		pkt[3] |= 1
	}
	if s.AngleSnapping {
		pkt[4] |= 0x10
	}
	if s.MotionSync {
		pkt[4] |= 1
	}
	for i, stage := range s.Stages {
		if stage.Value < 50 || stage.Value > 22000 {
			return nil, fmt.Errorf("DPI stage %d must be between 50 and 22,000.", i+1)
		}
		if stage.Enabled {
			pkt[5] |= 1 << i
		}
		pkt[8+i], pkt[16+i] = byte(stage.Value), byte(stage.Value>>8)
		if len(stage.Color) != 7 || stage.Color[0] != '#' {
			return nil, fmt.Errorf("Choose a valid color for stage %d.", i+1)
		}
		if _, err := hex.Decode(pkt[25+i*3:28+i*3], []byte(stage.Color[1:])); err != nil {
			return nil, fmt.Errorf("Choose a valid color for stage %d.", i+1)
		}
	}
	pkt[24], pkt[49] = byte(s.Active), 1
	setReportChecksum(pkt, 50)
	return pkt, nil
}

func setReportChecksum(pkt []byte, offset int) {
	var sum uint16
	for _, b := range pkt[3:offset] {
		sum += uint16(b)
	}
	binary.BigEndian.PutUint16(pkt[offset:], sum)
}

// Order in the panel: left, right, middle, back, forward, DPI, scroll down, scroll up.
// The write report puts scroll up before scroll down.
var buttonSlots = [...]int{0, 1, 2, 3, 4, 9, 17, 16}

type buttonSettings struct {
	Actions []int `json:"actions"`
}

func (s buttonSettings) report() ([]byte, error) {
	if len(s.Actions) != len(buttonSlots) {
		return nil, errors.New("Choose an action for each button.")
	}
	pkt := make([]byte, 59)
	pkt[0], pkt[1], pkt[2] = 0x08, 0x3B, 0x01
	for slot := 0; slot < 18; slot++ {
		pkt[3+slot*3] = 1 // Off
	}
	hasLeftClick := false
	for i, action := range s.Actions {
		switch action {
		case 1, 2, 3, 4, 5, 6, 7, 9, 10, 13, 14, 15, 22, 23, 24, 26, 27, 28, 32, 33:
			pkt[3+buttonSlots[i]*3] = byte(action)
			hasLeftClick = hasLeftClick || action == 2
		default:
			return nil, errors.New("Choose a supported button action.")
		}
	}
	if !hasLeftClick {
		return nil, errors.New("Keep at least one button assigned to left click.")
	}
	setReportChecksum(pkt, 57)
	return pkt, nil
}

type pollingSettings struct {
	Hz int `json:"hz"`
}

func (s pollingSettings) report() ([]byte, error) {
	var code byte
	switch s.Hz {
	case 125, 250, 500, 1000:
		code = byte(1000 / s.Hz)
	default:
		return nil, errors.New("Choose a supported polling rate.")
	}
	return []byte{0x06, 0x09, 0x01, code, ^code, 0, 0, 0, 0}, nil
}

type debounceSettings struct {
	DebounceMs int `json:"debounceMs"`
	SleepMin   int `json:"sleepMin"`
}

func (s debounceSettings) report() ([]byte, error) {
	switch s.DebounceMs {
	case 4, 8, 12, 16, 20:
	default:
		return nil, errors.New("Choose a supported debounce time (4–20 ms).")
	}
	switch s.SleepMin {
	case 1, 3, 5, 10, 15, 30:
	default:
		return nil, errors.New("Choose a supported sleep timer.")
	}
	pkt := make([]byte, 15)
	pkt[0], pkt[1], pkt[2] = 0x05, 0x0F, 0x01
	pkt[5] = 0x04 // brightness / default nibble preserved from G3
	pkt[9] = byte(s.SleepMin * 2)
	pkt[10] = byte(s.DebounceMs / 2)
	setReportChecksum(pkt, 11)
	return pkt, nil
}

func (h *hub) guiHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(h.guiStatus())
	})
	mux.HandleFunc("POST /api/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Open the panel using localhost.", http.StatusForbidden)
			return
		}
		if h.requestAuthFn == nil {
			http.Error(w, "Device authentication helper is not available.", http.StatusConflict)
			return
		}
		if err := h.requestAuthFn(); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /api/dpi", func(w http.ResponseWriter, r *http.Request) {
		var s dpiSettings
		if !decodeSettings(w, r, &s) {
			return
		}
		h.applyGUIReport(w, s)
	})
	mux.HandleFunc("POST /api/buttons", func(w http.ResponseWriter, r *http.Request) {
		var s buttonSettings
		if decodeSettings(w, r, &s) {
			h.applyGUIReport(w, s)
		}
	})
	mux.HandleFunc("POST /api/polling", func(w http.ResponseWriter, r *http.Request) {
		var s pollingSettings
		if decodeSettings(w, r, &s) {
			h.applyGUIReport(w, s)
		}
	})
	mux.HandleFunc("POST /api/debounce", func(w http.ResponseWriter, r *http.Request) {
		var s debounceSettings
		if decodeSettings(w, r, &s) {
			h.applyGUIReport(w, s)
		}
	})
	for path, asset := range map[string]string{
		"/{$}": "index.html", "/app.js": "app.js", "/style.css": "style.css",
		"/icon.svg": "icon.svg", "/icon.png": "icon.png",
	} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, guiAssets, "ui/"+asset)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "localhost:" + listenPort, "127.0.0.1:" + listenPort, "[::1]:" + listenPort:
		default:
			http.Error(w, "Open the panel using localhost.", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		mux.ServeHTTP(w, r)
	})
}

func decodeSettings(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Header.Get("Origin") != "http://"+r.Host {
		http.Error(w, "Open the panel using localhost.", http.StatusForbidden)
		return false
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		http.Error(w, "Expected JSON settings.", http.StatusUnsupportedMediaType)
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid settings.", http.StatusBadRequest)
		return false
	}
	return true
}

func (h *hub) applyGUIReport(w http.ResponseWriter, settings interface{ report() ([]byte, error) }) {
	pkt, err := settings.report()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if code, msg := h.sendPacedReport(g3DeviceID, pkt, true); code != http.StatusNoContent {
		http.Error(w, msg, code)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
