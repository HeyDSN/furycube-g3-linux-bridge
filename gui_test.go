package main

import (
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGUIApply(t *testing.T) {
	h, sent := testHub(t)
	t.Cleanup(func() { h.file.Close() })
	h.dev.sizes[0x05] = 15
	h.dev.sizes[0x06] = 9
	h.status = []byte{connWireless, 1, g3DeviceID, 0x41, 1, 78}
	h.seen = time.Now()
	handler := h.guiHandler()

	request := func(method, path, origin, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:"+listenPort+path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/", "/style.css", "/app.js", "/icon.svg", "/icon.png"} {
		if w := request("GET", path, "", ""); w.Code != http.StatusOK {
			t.Errorf("%s returned %d", path, w.Code)
		}
	}
	if w := request("GET", "/api/status", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"battery":78`) {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}

	const origin = "http://localhost:" + listenPort
	const buttons = `{"actions":[2,3,4,27,28,13,10,9]}`
	for _, tc := range []struct {
		path string
		body string
		hex  string
	}{
		{"/api/dpi", `{"stages":[{"value":800,"enabled":true,"color":"#ff0000"},{"value":1600,"enabled":true,"color":"#00ff00"},{"value":3500,"enabled":true,"color":"#0000ff"},{"value":4800,"color":"#000000"},{"value":8000,"color":"#000000"},{"value":22000,"color":"#000000"}],"active":3,"angleSnapping":true,"rippleControl":true}`,
			"04380101100700002040acc040f0000003060d121f55000003ff000000ff000000ff0000000000000000000000000000000106b100000000"},
		{"/api/buttons", buttons,
			"083b010200000300000400001b00001c00000100000100000100000100000d00000100000100000100000100000100000100000900000a0000006a"},
		{"/api/polling", `{"hz":500}`, "06090102fd00000000"},
		{"/api/debounce", `{"debounceMs":8,"sleepMin":3}`, "050f010000040000000604000e0000"},
	} {
		before := len(*sent)
		w := request("POST", tc.path, origin, tc.body)
		if w.Code != http.StatusNoContent || len(*sent) != before+1 {
			t.Fatalf("%s: got %d %s (%d writes)", tc.path, w.Code, w.Body.String(), len(*sent)-before)
		}
		if got := hex.EncodeToString((*sent)[before]); got != tc.hex {
			t.Errorf("%s: report %s, want %s", tc.path, got, tc.hex)
		}
	}
	for _, tc := range []struct {
		origin string
		body   string
		code   int
	}{
		{"https://evil.example", buttons, 403},
		{"http://localhost:8080", buttons, 403},
		{origin, `{"actions":[1,3,4,27,28,13,10,9]}`, 400},
		{origin, buttons + `{}`, 400},
	} {
		if w := request("POST", "/api/buttons", tc.origin, tc.body); w.Code != tc.code {
			t.Errorf("invalid apply returned %d, want %d", w.Code, tc.code)
		}
	}
	h.seen = time.Now().Add(-time.Minute)
	if w := request("POST", "/api/buttons", origin, buttons); w.Code != http.StatusConflict || len(*sent) != 4 {
		t.Errorf("apply while mouse asleep: got %d with %d total writes", w.Code, len(*sent))
	}
	h.seen = time.Now()
	if w := request("POST", "/api/debounce", origin, `{"debounceMs":200,"sleepMin":3}`); w.Code != http.StatusBadRequest {
		t.Errorf("invalid debounce returned %d, want 400", w.Code)
	}
}

func TestGUIApplyWired(t *testing.T) {
	h, sent := testHub(t)
	t.Cleanup(func() { h.file.Close() })
	h.dev = &deviceInfo{conn: connWired, sizes: map[byte]int{0x04: 52, 0x05: 13, 0x06: 9, 0x08: 59}}
	handler := h.guiHandler()
	const origin = "http://localhost:" + listenPort

	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	w := request("GET", "/api/status", "")
	body := w.Body.String()
	for _, want := range []string{`"connected":true`, `"connection":"USB"`, `"battery":null`} {
		if !strings.Contains(body, want) {
			t.Fatalf("wired status %s missing %s", body, want)
		}
	}

	cases := []struct {
		path    string
		body    string
		wantLen int
		wantHex string
	}{
		{"/api/dpi", `{"stages":[{"value":800,"enabled":true,"color":"#ff0000"},{"value":1600,"enabled":true,"color":"#00ff00"},{"value":3500,"enabled":true,"color":"#0000ff"},{"value":4800,"color":"#000000"},{"value":8000,"color":"#000000"},{"value":22000,"color":"#000000"}],"active":3,"angleSnapping":true,"rippleControl":true}`, 52, "04380101100700002040acc040f0000003060d121f55000003ff000000ff000000ff0000000000000000000000000000000106b1"},
		{"/api/debounce", `{"debounceMs":8,"sleepMin":3}`, 13, "050f010000040000000604000e"},
		{"/api/buttons", `{"actions":[2,3,4,27,28,13,10,9]}`, 59, "083b010200000300000400001b00001c00000100000100000100000100000d00000100000100000100000100000100000100000900000a0000006a"},
		{"/api/polling", `{"hz":500}`, 9, "06090102fd00000000"},
	}
	for _, tc := range cases {
		before := len(*sent)
		rec := request("POST", tc.path, tc.body)
		if rec.Code != http.StatusNoContent || len(*sent) != before+1 {
			t.Fatalf("wired %s: got %d %s (%d writes)", tc.path, rec.Code, rec.Body.String(), len(*sent)-before)
		}
		got := (*sent)[before]
		if len(got) != tc.wantLen || hex.EncodeToString(got) != tc.wantHex {
			t.Errorf("wired %s: got (%d) %s, want (%d) %s", tc.path, len(got), hex.EncodeToString(got), tc.wantLen, tc.wantHex)
		}
	}
}

func TestWritePacingAndAck(t *testing.T) {
	h, sent := testHub(t)
	t.Cleanup(func() { h.file.Close() })
	h.dev.sizes[0x05] = 15
	h.status = []byte{connWireless, 1, g3DeviceID, 0x41, 1, 80}
	h.seen = time.Now()
	h.minWriteGap = 120 * time.Millisecond
	h.ackTimeout = 500 * time.Millisecond

	pkt, err := (debounceSettings{DebounceMs: 8, SleepMin: 3}).report()
	if err != nil {
		t.Fatal(err)
	}

	// First write: send matching ACK shortly after write starts so it returns well before timeout.
	go func() {
		time.Sleep(25 * time.Millisecond)
		h.notifyAck(0x05, true)
	}()
	start := time.Now()
	if code, msg := h.sendPacedReport(g3DeviceID, pkt, true); code != http.StatusNoContent {
		t.Fatalf("first write: %d %s", code, msg)
	}
	if d := time.Since(start); d >= 450*time.Millisecond {
		t.Errorf("ACK did not wake waiter promptly: took %v", d)
	}

	// Second write immediately after must respect minWriteGap cooldown.
	go func() {
		time.Sleep(150 * time.Millisecond)
		h.notifyAck(0x05, true)
	}()
	start2 := time.Now()
	if code, msg := h.sendPacedReport(g3DeviceID, pkt, true); code != http.StatusNoContent {
		t.Fatalf("second write: %d %s", code, msg)
	}
	if d := time.Since(start2); d < 110*time.Millisecond {
		t.Errorf("write pacing did not wait minWriteGap: took %v", d)
	}
	if len(*sent) != 2 {
		t.Errorf("got %d writes, want 2", len(*sent))
	}
}

func TestGUIAuthEndpointAndStatus(t *testing.T) {
	h := newHub(false)
	h.permDenied = true
	h.authStatusFn = func() (bool, bool, string) {
		return false, true, "Authentication cancelled."
	}
	handler := h.guiHandler()
	const origin = "http://localhost:" + listenPort

	req := httptest.NewRequest("GET", origin+"/api/status", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	body := w.Body.String()
	for _, want := range []string{`"needsAuth":true`, `"canElevate":true`, `"authError":"Authentication cancelled."`} {
		if !strings.Contains(body, want) {
			t.Errorf("status %s missing %s", body, want)
		}
	}

	postAuth := func(reqOrigin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", origin+"/api/auth", nil)
		r.Header.Set("Origin", reqOrigin)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}
	if w := postAuth("https://evil.example"); w.Code != http.StatusForbidden {
		t.Errorf("foreign origin auth returned %d, want 403", w.Code)
	}
	if w := postAuth(origin); w.Code != http.StatusConflict {
		t.Errorf("missing auth handler returned %d, want 409", w.Code)
	}
	called := false
	h.requestAuthFn = func() error {
		called = true
		return nil
	}
	if w := postAuth(origin); w.Code != http.StatusAccepted || !called {
		t.Errorf("auth trigger returned %d (called=%v), want 202 and called=true", w.Code, called)
	}
	h.requestAuthFn = func() error {
		return errors.New("pkexec missing")
	}
	if w := postAuth(origin); w.Code != http.StatusServiceUnavailable {
		t.Errorf("auth error returned %d, want 503", w.Code)
	}
}
