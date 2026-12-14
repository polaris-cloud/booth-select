package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	root, err := canonical(t.TempDir())
	must(t, err)
	s := &server{settings: Settings{Root: root}}
	now := time.Date(2026, 12, 13, 16, 0, 0, 0, time.FixedZone("CST", 8*3600))
	add := func(name string, tm time.Time) {
		path := filepath.Join(root, name)
		must(t, os.MkdirAll(filepath.Dir(path), 0700))
		must(t, os.WriteFile(path, []byte("mock"), 0600))
		must(t, os.Chtimes(path, tm, tm))
	}
	add("昨日/Prints/a.jpg", now.Add(-17*time.Hour))
	add("明日/Prints/b.png", now.Add(8*time.Hour))
	add("昨日/Prints/a.gif", now)
	add("昨日/Prints/nested/test.jpg", now)
	add("昨日/Prints/.hidden.png", now)
	add("昨日-交付-2/Prints/a.jpg", now)
	add(".boothselect-123/Prints/b.jpg", now)
	events, err := s.discover(now)
	must(t, err)
	if len(events) != 0 {
		t.Fatal(events)
	}
	add("婚礼 A/Prints/a.JPG", now.Add(-16*time.Hour))
	add("婚礼 A/Originals/a.png", now.Add(-time.Hour))
	events, err = s.discover(now)
	must(t, err)
	if len(events) != 1 || events[0].Count != 2 || events[0].Latest != "15:00:00" {
		t.Fatal(events)
	}
	path, err := s.eventPath(events[0].Key, now)
	must(t, err)
	if path != filepath.Join(root, "婚礼 A") {
		t.Fatal(path)
	}
	old := events[0].Key
	add("年会/Originals/new.JpEg", now)
	events, err = s.discover(now)
	must(t, err)
	if len(events) != 2 || events[0].Name != "年会" {
		t.Fatal(events)
	}
	for _, id := range []string{old, "../Prints", "", "年会"} {
		if _, err = s.eventPath(id, now); err == nil {
			t.Fatal("accepted stale or untrusted event")
		}
	}
	add("年会/Originals/tomorrow.jpg", now.AddDate(0, 0, 1))
	if _, err = s.eventPath(events[0].Key, now.AddDate(0, 0, 1)); err == nil {
		t.Fatal("midnight")
	}
	// Keep the original alive to avoid an inode reuse on Unix.
	must(t, os.Rename(path, filepath.Join(root, "moved")))
	add("婚礼 A/Prints/b.JPG", now)
	if _, err = s.eventPath(events[1].Key, now); err == nil {
		t.Fatal("accepted replaced folder")
	}
	if err = os.Symlink(filepath.Join(root, "年会"), filepath.Join(root, "外部链接")); err == nil {
		events, err = s.discover(now)
		must(t, err)
		for _, e := range events {
			if e.Name == "外部链接" {
				t.Fatal("scanned link")
			}
		}
	}
}

func TestRememberSettings(t *testing.T) {
	event, store, out := fixture(t)
	parent := filepath.Join(filepath.Dir(event), "Events")
	must(t, os.Mkdir(parent, 0700))
	s := &server{store: store}
	pick := func(p string) { s.picker = func() (string, error) { return p, nil } }
	pick(event)
	if _, err := s.configure("root", request{}); err == nil {
		t.Fatal("single session used as root")
	}
	pick(parent)
	_, err := s.configure("root", request{})
	must(t, err)
	if _, err = s.configure("output", request{}); err == nil {
		t.Fatal("export overlaps root")
	}
	pick(out)
	_, err = s.configure("output", request{})
	must(t, err)
	pick("")
	_, err = s.configure("output", request{})
	must(t, err)
	_, err = s.configure("toggle-updates", request{Enabled: true})
	must(t, err)
	cfg, err := readSettings(store)
	must(t, err)
	if cfg.Root != parent || cfg.Output != out || !cfg.AutoCheck {
		t.Fatal(cfg)
	}
	s = &server{store: store, settings: cfg}
	a, err := loadAlbum(event, store)
	must(t, err)
	s.album = a
	req := request{ID: a.ID, Revision: a.Revision}
	pick(parent)
	if _, err = s.action("destination", req); err == nil {
		t.Fatal("temporary export in another event")
	}
	dest, err := s.action("default", req)
	must(t, err)
	expected := filepath.Join(out, a.Name+"-交付")
	if dest != expected {
		t.Fatal(dest)
	}
	req.Target = expected
	must(t, os.Mkdir(expected, 0700))
	if _, err = s.action("export", req); err == nil {
		t.Fatal("overwriting")
	}
	dest, err = s.action("default", req)
	must(t, err)
	if dest != expected+"-2" {
		t.Fatal(dest)
	}
	temp, err := canonical(t.TempDir())
	must(t, err)
	pick(temp)
	_, err = s.action("destination", req)
	must(t, err)
	if filepath.Dir(s.target) != temp || s.settings.Output != out {
		t.Fatal("temporary override changed defaults")
	}
	must(t, os.Rename(out, out+"-gone"))
	if _, err = s.action("default", req); err == nil || s.target != "" {
		t.Fatal("unavailable output")
	}
	must(t, os.Remove(parent))
	if _, err = s.discover(time.Now()); err == nil {
		t.Fatal("missing root")
	}
	for _, op := range []string{"root", "output", "toggle-updates"} {
		_, err = s.configure(op, request{Clear: true})
		must(t, err)
	}
	cfg, err = readSettings(store)
	must(t, err)
	if cfg != (Settings{}) {
		t.Fatal(cfg)
	}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVersionCheck(t *testing.T) {
	const dummy = "test-only"
	if u := checkRelease(context.Background(), fakeTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("no credential must not call network")
		return nil, nil
	}), ""); u.Available {
		t.Fatal(u)
	}
	for _, c := range []struct {
		status    int
		reply     string
		available bool
	}{
		{200, `{"tag_name":"v0.10.0"}`, true},
		{200, `{"tag_name":"0.1.0"}`, false},
		{200, `{"tag_name":"v2.0.0","draft":true}`, false},
		{200, `{"tag_name":"v2.0.0-beta"}`, false},
		{200, "invalid", false}, {404, "", false}, {403, "", false}, {0, "", false},
	} {
		client := fakeTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != releaseAPI || req.Method != "GET" || req.Body != nil || req.Header.Get("Authorization") != "Bearer "+dummy {
				t.Fatal("unexpected request")
			}
			if c.status == 0 {
				return nil, errors.New(dummy)
			}
			return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(c.reply))}, nil
		})
		result := checkRelease(context.Background(), client, dummy)
		if result.Available != c.available || result.Message == "" || strings.Contains(result.Message, dummy) {
			t.Fatal(result)
		}
	}
	s := &server{}
	if s.updateStatus(context.Background()).Message != "自动检查已关闭" {
		t.Fatal("not opt in")
	}
}
