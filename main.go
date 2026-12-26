package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64

//go:embed web/*
var web embed.FS

type server struct {
	mu                  sync.Mutex
	host, secret, store string
	album               *Album
	settings            Settings
	events              []Event
	target              string
	relaunch            string
	picker              func() (string, error)
	stop                context.CancelFunc
	progressMu          sync.Mutex
	progress            Progress
}

func runPicker(cmd string, args ...string) (string, error) {
	proc := exec.Command(cmd, args...)
	hidePickerConsole(proc)
	result, err := proc.Output()
	if err != nil {
		return "", errors.New("无法打开系统文件夹选择器，请检查系统权限")
	}
	return strings.TrimRight(string(result), "\r\n"), nil
}

func (s *server) report(p Progress) {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	s.progress = p
}

type request struct {
	ID, Revision   string
	Target         string
	Excluded       []int
	Event          string
	Clear, Enabled bool
}

func (s *server) action(op string, req request) (any, error) {
	a := s.album
	switch op {
	case "settings":
		return struct {
			Settings
			Version string
		}{s.settings, version}, nil
	case "root", "output", "toggle-updates":
		return s.configure(op, req)
	case "events":
		return s.discover(time.Now())
	case "current":
		return a, nil
	case "exit":
		s.stop()
		return true, nil
	case "open", "reload", "event":
		var path string
		if op == "event" {
			selected, err := s.eventPath(req.Event, time.Now())
			if err != nil {
				return nil, err
			}
			path = selected
		} else if op == "open" {
			selected, err := s.picker()
			if err != nil || selected == "" {
				return nil, err
			}
			path = selected
		} else {
			if a == nil || req.ID != a.ID {
				return nil, errors.New("活动已切换，请刷新页面")
			}
			path = a.source
		}
		next, err := loadAlbum(path, s.store)
		if err != nil {
			return nil, err
		}
		s.album = next
		s.events = nil
		s.target = ""
		return next, nil
	}
	if a == nil || a.ID != req.ID || a.Revision != req.Revision {
		return nil, errors.New("选片记录已在其他页面更新，请刷新后重新核对")
	}
	switch op {
	case "save":
		if req.Excluded == nil {
			return nil, errors.New("缺少选择清单")
		}
		if err := a.save(req.Excluded); err != nil {
			return nil, err
		}
		s.target = ""
		return a.Revision, nil
	case "default":
		target, err := s.defaultDestination(a)
		s.target = target
		return target, err
	case "destination":
		parent, err := s.picker()
		if err != nil || parent == "" {
			return nil, err
		}
		s.target, err = s.deliveryPath(a, parent)
		return s.target, err
	case "export":
		if req.Target == "" || req.Target != s.target {
			return nil, errors.New("交付位置已改变，请返回并重新确认")
		}
		if actual, err := s.deliveryPath(a, filepath.Dir(s.target)); err != nil || actual != s.target {
			return nil, errors.New("交付位置不可用或已被占用，请重新确认")
		}
		if err := a.export(s.target, s.report); err != nil {
			return nil, err
		}
		path := s.target
		s.target = ""
		return path, nil
	}
	return nil, errors.New("操作无效")
}

func (s *server) api(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "http://"+s.host || !hmac.Equal([]byte(r.Header.Get("X-Booth")), []byte(s.secret)) {
		http.Error(w, "请从本地启动器重新打开", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	op := r.PathValue("op")
	if op == "updates" {
		json.NewEncoder(w).Encode(s.updateStatus(r.Context()))
		return
	}
	if op == "update" {
		s.mu.Lock()
		defer s.mu.Unlock()
		latest, err := s.installUpdate(r.Context())
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		json.NewEncoder(w).Encode(struct{ Latest string }{latest})
		return
	}
	if op == "progress" {
		s.progressMu.Lock()
		defer s.progressMu.Unlock()
		json.NewEncoder(w).Encode(s.progress)
		return
	}
	var req request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req) != nil {
		http.Error(w, "请求格式错误", 400)
		return
	}
	// Serialize changes, including publication, so a second tab can't edit a frozen list.
	s.mu.Lock()
	defer s.mu.Unlock()
	result, err := s.action(op, req)
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	json.NewEncoder(w).Encode(result)
}

func proof(secret, challenge string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(challenge))
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(web, "web")
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("POST /api/{op}", s.api)
	mux.HandleFunc("GET /photo/{id}/{index}", s.image)
	mux.HandleFunc("GET /instance/{challenge}", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, proof(s.secret, r.PathValue("challenge")))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "仅限本机访问", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func resume(host, record string) bool {
	secret, err := os.ReadFile(record)
	if err != nil || len(secret) != 40 {
		return false
	}
	challenge := nonce()
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	url := "http://" + host
	res, err := client.Get(url + "/instance/" + challenge)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 128))
	if err != nil || string(b) != proof(string(secret), challenge) {
		return false
	}
	return browser(url+"/#"+string(secret)) == nil
}

func run() error {
	port := flag.Int("port", 42761, "本机端口")
	off := flag.Bool("no-browser", false, "仅在本机终端显示访问地址")
	flag.Parse()
	if exe, err := os.Executable(); err == nil {
		if real, err := canonical(exe); err == nil {
			cleanupBackup(real)
		}
	}
	var relaunch string
	err := func() error {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		store := filepath.Join(base, "BoothSelect")
		if err = os.MkdirAll(store, 0700); err != nil {
			return err
		}
		store, err = canonical(store)
		if err != nil {
			return err
		}
		host := fmt.Sprintf("127.0.0.1:%d", *port)
		record := filepath.Join(store, fmt.Sprintf("session-%d", *port))
		lock, err := os.OpenFile(filepath.Join(store, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		defer lock.Close()
		if err = lockFile(lock); err != nil {
			if !*off && resume(host, record) {
				return nil
			}
			return fmt.Errorf("无法独占本机进度目录，请检查是否已在其他端口启动：%w", err)
		}
		listener, err := net.Listen("tcp4", host)
		if err != nil {
			return fmt.Errorf("端口 %d 不可用。请关闭冲突程序，或以 -port 42762 启动", *port)
		}
		defer listener.Close()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		settings, err := readSettings(store)
		if err != nil {
			return err
		}
		s := &server{store: store, host: listener.Addr().String(), secret: nonce(), picker: chooseDir, stop: stop, settings: settings}
		if err = os.WriteFile(record, []byte(s.secret), 0600); err != nil {
			return err
		}
		defer os.Remove(record)
		srv := http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
		done := make(chan error, 1)
		go func() { done <- srv.Serve(listener) }()
		url := "http://" + s.host + "/#" + s.secret
		fmt.Println("BoothSelect 已启动。请保留本窗口，退出请按 Ctrl+C 或点击网页中的退出。")
		if *off {
			fmt.Println(url)
		} else if err = browser(url); err != nil {
			return fmt.Errorf("无法打开默认浏览器，请检查系统浏览器设置：%w", err)
		}
		select {
		case <-ctx.Done():
			err = srv.Shutdown(context.Background())
			relaunch = s.relaunch
			return err
		case err := <-done:
			return err
		}
	}()
	if err == nil && relaunch != "" {
		return exec.Command(relaunch, os.Args[1:]...).Start()
	}
	return err
}

func main() {
	if err := run(); err != nil {
		startupError(err)
		os.Exit(1)
	}
}
