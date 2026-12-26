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

func TestDiscoverEvents(t *testing.T) {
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
	// Non-event folders, hidden folders, and export folders are ignored.
	add("普通目录/notes.txt", now)
	add("昨日-交付-2/Prints/a.jpg", now)
	add(".boothselect-123/Prints/b.jpg", now)
	events, err := s.discover(now)
	must(t, err)
	if len(events) != 0 {
		t.Fatal(events)
	}
	// Events from any date (including yesterday, tomorrow, and empty Prints/Originals) are listed.
	add("昨日/Prints/a.jpg", now.Add(-17*time.Hour))
	add("昨日/Prints/a.gif", now)
	add("昨日/Prints/nested/test.jpg", now)
	add("昨日/Prints/.hidden.png", now)
	add("明日/Prints/b.png", now.Add(8*time.Hour))
	must(t, os.MkdirAll(filepath.Join(root, "空活动", "Originals"), 0700))
	add("婚礼 A/Prints/a.JPG", now.Add(-16*time.Hour))
	add("婚礼 A/Originals/a.png", now.Add(-time.Hour))
	events, err = s.discover(now)
	must(t, err)
	if len(events) != 4 {
		t.Fatalf("got %d events: %+v", len(events), events)
	}
	byName := map[string]Event{}
	for _, e := range events {
		byName[e.Name] = e
	}
	if e := byName["昨日"]; e.Count != 1 || e.Prints != 1 || e.Originals != 0 || e.Latest != "2026-12-12 23:00:00" || e.CreatedAt == 0 {
		t.Fatalf("unexpected 昨日: %+v", e)
	}
	if e := byName["明日"]; e.Count != 1 || e.Latest != "2026-12-14 00:00:00" {
		t.Fatalf("unexpected 明日: %+v", e)
	}
	if e := byName["空活动"]; e.Count != 0 || e.Latest != "" || e.LatestAt != 0 || e.Created == "" {
		t.Fatalf("unexpected 空活动: %+v", e)
	}
	if e := byName["婚礼 A"]; e.Count != 2 || e.Prints != 1 || e.Originals != 1 || e.Latest != "2026-12-13 15:00:00" {
		t.Fatalf("unexpected 婚礼 A: %+v", e)
	}
	path, err := s.eventPath(byName["婚礼 A"].Key, now)
	must(t, err)
	if path != filepath.Join(root, "婚礼 A") {
		t.Fatal(path)
	}
	emptyPath, err := s.eventPath(byName["空活动"].Key, now)
	must(t, err)
	if emptyPath != filepath.Join(root, "空活动") {
		t.Fatal(emptyPath)
	}
	old := byName["婚礼 A"].Key
	add("年会/Originals/new.JpEg", now)
	events, err = s.discover(now)
	must(t, err)
	if len(events) != 5 {
		t.Fatalf("got %d events: %+v", len(events), events)
	}
	for _, id := range []string{old, "../Prints", "", "年会"} {
		if _, err = s.eventPath(id, now); err == nil {
			t.Fatal("accepted stale or untrusted event")
		}
	}
	byName = map[string]Event{}
	for _, e := range events {
		byName[e.Name] = e
	}
	// Keep the original alive to avoid an inode reuse on Unix.
	must(t, os.Rename(path, filepath.Join(root, "moved")))
	add("婚礼 A/Prints/b.JPG", now)
	if _, err = s.eventPath(byName["婚礼 A"].Key, now); err == nil {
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
	// Public releases work without a token and omit the Authorization header.
	u := checkRelease(context.Background(), fakeTransport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "" || req.Header.Get("User-Agent") == "" {
			t.Fatalf("unexpected headers without token: %v", req.Header)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v0.10.0"}`))}, nil
	}), "")
	if !u.Available || u.Latest != "v0.10.0" {
		t.Fatalf("tokenless public release check failed: %+v", u)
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

func TestApplyUpdate(t *testing.T) {
	const dummy = "test-only"
	dir := t.TempDir()
	exe := filepath.Join(dir, "BoothSelect.exe")
	must(t, os.WriteFile(exe, []byte("old-binary"), 0700))

	newPayload := []byte("new-verified-binary-payload")
	sumHex, err := digest(strings.NewReader(string(newPayload)))
	must(t, err)
	releaseJSON := `{"tag_name":"v0.10.0","assets":[` +
		`{"name":"BoothSelect.exe","url":"` + releaseAssetPrefix + `101"},` +
		`{"name":"SHA256SUMS.txt","url":"` + releaseAssetPrefix + `102"}]}`

	makeTransport := func(sumBody, exeRedirect string) http.RoundTripper {
		return fakeTransport(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case releaseAPI:
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(releaseJSON))}, nil
			case releaseAssetPrefix + "102":
				if req.Header.Get("Authorization") != "Bearer "+dummy || req.Header.Get("Accept") != "application/octet-stream" {
					t.Fatalf("unexpected checksum request headers: %v", req.Header)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(sumBody))}, nil
			case releaseAssetPrefix + "101":
				if req.Header.Get("Authorization") != "Bearer "+dummy {
					t.Fatalf("missing auth header on asset API")
				}
				return &http.Response{
					StatusCode: 302,
					Header:     http.Header{"Location": []string{exeRedirect}},
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			case "https://objects.githubusercontent.com/signed/BoothSelect.exe":
				if req.Header.Get("Authorization") != "" {
					t.Fatal("leaked GitHub token to object storage redirect")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(newPayload)))}, nil
			default:
				t.Fatalf("unexpected url %s", req.URL.String())
				return nil, nil
			}
		})
	}

	// 1. Reject untrusted redirect host without touching current executable.
	if _, err := applyUpdate(context.Background(), makeTransport(sumHex+"  BoothSelect.exe\n", "https://evil.example/BoothSelect.exe"), dummy, exe); err == nil {
		t.Fatal("accepted untrusted redirect host")
	}
	got, err := os.ReadFile(exe)
	must(t, err)
	if string(got) != "old-binary" {
		t.Fatalf("exe modified after redirect failure: %q", got)
	}

	// 2. Reject SHA256 mismatch and clean up temp file without touching current executable.
	badSum := strings.Repeat("0", 64) + "  BoothSelect.exe\n"
	if _, err := applyUpdate(context.Background(), makeTransport(badSum, "https://objects.githubusercontent.com/signed/BoothSelect.exe"), dummy, exe); err == nil {
		t.Fatal("accepted bad sha256")
	}
	entries, err := os.ReadDir(dir)
	must(t, err)
	if len(entries) != 1 || entries[0].Name() != "BoothSelect.exe" {
		t.Fatalf("leftover temp files after bad checksum: %v", entries)
	}

	// 3. Valid tokenless public update replaces exe, keeps .old backup, and cleanupBackup removes .old.
	noAuthTransport := fakeTransport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected Authorization header on tokenless request: %s", req.URL)
		}
		switch req.URL.String() {
		case releaseAPI:
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(releaseJSON))}, nil
		case releaseAssetPrefix + "102":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(sumHex + "  BoothSelect.exe\n"))}, nil
		case releaseAssetPrefix + "101":
			return &http.Response{
				StatusCode: 302,
				Header:     http.Header{"Location": []string{"https://objects.githubusercontent.com/signed/BoothSelect.exe"}},
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		case "https://objects.githubusercontent.com/signed/BoothSelect.exe":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(newPayload)))}, nil
		default:
			t.Fatalf("unexpected url %s", req.URL.String())
			return nil, nil
		}
	})
	latest, err := applyUpdate(context.Background(), noAuthTransport, "", exe)
	must(t, err)
	if latest != "v0.10.0" {
		t.Fatalf("latest=%q", latest)
	}
	got, err = os.ReadFile(exe)
	must(t, err)
	if string(got) != string(newPayload) {
		t.Fatalf("exe content=%q, want %q", got, newPayload)
	}
	oldData, err := os.ReadFile(exe + ".old")
	must(t, err)
	if string(oldData) != "old-binary" {
		t.Fatalf("backup content=%q", oldData)
	}
	cleanupBackup(exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatalf("backup not cleaned up: %v", err)
	}

	// 4. Optional token is sent to GitHub API and stripped on redirect.
	must(t, os.WriteFile(exe, []byte("old-binary"), 0700))
	latest, err = applyUpdate(context.Background(), makeTransport(sumHex+"  BoothSelect.exe\n", "https://objects.githubusercontent.com/signed/BoothSelect.exe"), dummy, exe)
	must(t, err)
	if latest != "v0.10.0" {
		t.Fatalf("latest=%q", latest)
	}
	cleanupBackup(exe)
}
