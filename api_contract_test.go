package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func postAPI(t *testing.T, s *server, op, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://"+s.host+"/api/"+op, strings.NewReader(body))
	req.Header.Set("Origin", "http://"+s.host)
	req.Header.Set("X-Booth", s.secret)
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, req)
	return w
}

func TestHTTPAPIContracts(t *testing.T) {
	event, store, _ := fixture(t)
	root := filepath.Join(filepath.Dir(event), "Events")
	must(t, os.Mkdir(root, 0700))
	must(t, os.Rename(event, filepath.Join(root, filepath.Base(event))))
	// Include a past-date event and an empty valid event directory.
	past := filepath.Join(root, "往期活动")
	must(t, os.MkdirAll(filepath.Join(past, "Prints"), 0700))
	sample, err := os.ReadFile(filepath.Join(root, filepath.Base(event), "Prints", "001.jpg"))
	must(t, err)
	oldPic := filepath.Join(past, "Prints", "old.jpg")
	must(t, os.WriteFile(oldPic, sample, 0600))
	yesterday := time.Now().Add(-30 * time.Hour)
	must(t, os.Chtimes(oldPic, yesterday, yesterday))
	must(t, os.MkdirAll(filepath.Join(root, "空活动", "Originals"), 0700))
	// Non-event folder without Prints/Originals must not appear.
	must(t, os.MkdirAll(filepath.Join(root, "杂项"), 0700))

	s := &server{
		host:     "127.0.0.1:42761",
		secret:   nonce(),
		store:    store,
		settings: Settings{Root: root},
	}

	// 1. /api/settings contract
	w := postAPI(t, s, "settings", `{}`)
	if w.Code != http.StatusOK {
		t.Fatalf("settings status=%d body=%s", w.Code, w.Body.String())
	}
	var cfg map[string]any
	must(t, json.Unmarshal(w.Body.Bytes(), &cfg))
	for _, field := range []string{"Root", "Output", "AutoCheck", "Version"} {
		if _, ok := cfg[field]; !ok {
			t.Fatalf("/api/settings missing JSON field %q in %v", field, cfg)
		}
	}

	// 2. /api/events contract (all dates + empty valid folder)
	w = postAPI(t, s, "events", `{}`)
	if w.Code != http.StatusOK {
		t.Fatalf("events status=%d body=%s", w.Code, w.Body.String())
	}
	var events []map[string]any
	must(t, json.Unmarshal(w.Body.Bytes(), &events))
	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d: %v", len(events), events)
	}
	var sampleKey string
	for _, item := range events {
		for _, field := range []string{"Key", "Name", "Created", "CreatedAt", "Latest", "LatestAt", "Count", "Prints", "Originals"} {
			if _, ok := item[field]; !ok {
				t.Fatalf("/api/events item missing JSON field %q in %v", field, item)
			}
		}
		if item["Name"] == "示例 活动" {
			sampleKey, _ = item["Key"].(string)
		}
	}
	if sampleKey == "" {
		t.Fatalf("missing 示例 活动 in %v", events)
	}

	// 3. /api/event opens selected event and /api/current matches expected Album schema
	w = postAPI(t, s, "event", `{"Event":"`+sampleKey+`"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("open event status=%d body=%s", w.Code, w.Body.String())
	}
	w = postAPI(t, s, "current", `{}`)
	if w.Code != http.StatusOK {
		t.Fatalf("current status=%d body=%s", w.Code, w.Body.String())
	}
	var album map[string]any
	must(t, json.Unmarshal(w.Body.Bytes(), &album))
	for _, field := range []string{"ID", "Name", "Revision", "Photos", "ByTime"} {
		if _, ok := album[field]; !ok {
			t.Fatalf("/api/current missing JSON field %q in %v", field, album)
		}
	}

	// 4. Error contracts: invalid JSON -> 400, unknown op -> 409, unknown event key -> 409
	if w := postAPI(t, s, "events", `{bad`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status=%d, want 400", w.Code)
	}
	if w := postAPI(t, s, "nonexistent", `{}`); w.Code != http.StatusConflict {
		t.Fatalf("unknown op status=%d, want 409", w.Code)
	}
	if w := postAPI(t, s, "event", `{"Event":"stale-key"}`); w.Code != http.StatusConflict {
		t.Fatalf("stale event key status=%d, want 409", w.Code)
	}
}
