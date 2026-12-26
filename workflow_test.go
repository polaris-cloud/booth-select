package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (string, string, string) {
	t.Helper()
	base, err := canonical(t.TempDir())
	must(t, err)
	event, store, out := filepath.Join(base, "示例 活动"), filepath.Join(base, "data"), filepath.Join(base, "output")
	for _, path := range []string{store, out, filepath.Join(event, "Prints"), filepath.Join(event, "Originals"), filepath.Join(event, "Prints", "nested")} {
		must(t, os.MkdirAll(path, 0700))
	}
	for j, dir := range folders {
		for i := 1; i <= 3*(j+1); i++ {
			w, h := 240, 360
			if j == 1 {
				w, h = 450, 300
			}
			im := image.NewRGBA(image.Rect(0, 0, w, h))
			for x := range w {
				for y := range h {
					col := color.RGBA{uint8(40 + i*25 + x/6), uint8(91 + y/4), uint8(175 - i*14 + y/8), 255}
					if (x-w*2/3)*(x-w*2/3)+(y-h/3)*(y-h/3) < 900 {
						col = color.RGBA{255, 230, 146, 255}
					}
					if y > h/2+(x+i*45)%150/3 {
						col = color.RGBA{25, uint8(41 + x/8), uint8(30 + i*9), 255}
					}
					im.SetRGBA(x, y, col)
				}
			}
			var buf bytes.Buffer
			ext := "jpg"
			if i == 2 {
				ext = "PNG"
				must(t, png.Encode(&buf, im))
			} else {
				if i == 3 {
					ext = "JpEg"
				}
				must(t, jpeg.Encode(&buf, im, nil))
			}
			must(t, os.WriteFile(filepath.Join(event, dir, fmt.Sprintf("%03d.%s", i, ext)), buf.Bytes(), 0600))
		}
	}
	must(t, os.WriteFile(filepath.Join(event, "Originals", "ignore.mp4"), []byte("video"), 0600))
	must(t, os.WriteFile(filepath.Join(event, "Prints", "nested", "skip.jpg"), nil, 0600))
	return event, store, out
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	must(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			name, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(name)] = key(string(b))
		}
		return nil
	}))
	return files
}

func TestWorkflow(t *testing.T) {
	event, store, out := fixture(t)
	before := snapshot(t, event)
	a, err := loadAlbum(event, store)
	must(t, err)
	if len(a.Photos) != 9 {
		t.Fatal(a.Photos)
	}
	for _, p := range a.Photos {
		if p.Problem != "" {
			t.Fatal(p)
		}
	}
	must(t, a.save([]int{0, 4, 5}))
	must(t, a.save([]int{0, 4}))
	a, err = loadAlbum(event, store)
	must(t, err)
	if !a.Photos[0].Excluded || a.Photos[3].Excluded || !a.Photos[4].Excluded || len(a.Changes) > 0 {
		t.Fatal("恢复状态有误")
	}
	target, err := destination(a, out)
	must(t, err)
	must(t, a.export(target, func(Progress) {}))
	files := snapshot(t, target)
	if len(files) != 7 || files["Originals/001.jpg"] == "" || files["Prints/001.jpg"] != "" || files["Originals/002.PNG"] != "" {
		t.Fatal(files)
	}
	for name, hash := range files {
		if before[name] != hash {
			t.Fatal(name)
		}
	}
	after := snapshot(t, event)
	if len(before) != len(after) {
		t.Fatal(after)
	}
	for name, hash := range before {
		if after[name] != hash {
			t.Fatal(name)
		}
	}
	if err = a.export(target, func(Progress) {}); err == nil {
		t.Fatal("覆盖了已有目录")
	}
	if _, err = destination(a, event); err == nil {
		t.Fatal("目标不可落在活动目录内")
	}
}

func TestSubstitutionAndCorruption(t *testing.T) {
	event, store, out := fixture(t)
	a, err := loadAlbum(event, store)
	must(t, err)
	must(t, a.save([]int{0}))
	path := filepath.Join(event, a.Photos[0].Path)
	st, err := os.Stat(path)
	must(t, err)
	b, err := os.ReadFile(path)
	must(t, err)
	b[len(b)-5] ^= 1
	must(t, os.WriteFile(path, b, 0600))
	must(t, os.Chtimes(path, st.ModTime(), st.ModTime()))
	target, err := destination(a, out)
	must(t, err)
	if err = a.export(target, func(Progress) {}); err == nil || !strings.Contains(err.Error(), "已变化") {
		t.Fatal(err)
	}
	a, err = loadAlbum(event, store)
	must(t, err)
	if a.Photos[0].Excluded || len(a.Changes) != 1 {
		t.Fatal("替换文件沿用旧状态")
	}
	path = filepath.Join(event, "Originals", "002.PNG")
	b, err = os.ReadFile(path)
	must(t, err)
	must(t, os.WriteFile(path, b[:len(b)/2], 0600))
	a, err = loadAlbum(event, store)
	must(t, err)
	must(t, a.save([]int{0}))
	if err = a.export(target, func(Progress) {}); err == nil || !strings.Contains(err.Error(), "002.PNG") {
		t.Fatal(err)
	}
	if _, err = os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("不完整导出被发布")
	}
	must(t, a.save([]int{0, 4}))
	must(t, a.export(target, func(Progress) {}))
}

func TestRetryAndNoClobber(t *testing.T) {
	event, store, out := fixture(t)
	a, err := loadAlbum(event, store)
	must(t, err)
	target, err := destination(a, out)
	must(t, err)
	stage, err := stageFor(a, target, a.Photos)
	must(t, err)
	must(t, os.Mkdir(filepath.Join(stage, "Prints"), 0700))
	must(t, os.WriteFile(filepath.Join(stage, "Prints", "001.jpg"), []byte("partial"), 0600))
	must(t, os.WriteFile(filepath.Join(stage, "unexpected"), nil, 0600))
	if err = a.export(target, func(Progress) {}); err == nil {
		t.Fatal("忽略额外文件")
	}
	must(t, os.Remove(filepath.Join(stage, "unexpected")))
	err = a.export(target, func(p Progress) {
		if p.Phase == "复查源文件" {
			must(t, os.Mkdir(target, 0700))
		}
	})
	if err == nil {
		t.Fatal("覆盖了并发创建的目录")
	}
	must(t, os.Remove(target))
	must(t, a.export(target, func(p Progress) {
		if p.Phase == "复制中" {
			t.Fatal("应复用校验成功的任务文件")
		}
	}))
	if len(snapshot(t, target)) != 9 {
		t.Fatal("重试后文件缺失")
	}
}

func TestDirectoryLimits(t *testing.T) {
	event, store, out := fixture(t)
	must(t, os.Rename(filepath.Join(event, "Originals"), filepath.Join(out, "Other")))
	_ = os.Symlink(filepath.Join(out, "Other", "001.jpg"), filepath.Join(event, "Prints", "external.jpg"))
	a, err := loadAlbum(event, store)
	must(t, err)
	if len(a.Photos) != 3 || len(a.Missing) != 1 {
		t.Fatal("目录过滤错误")
	}
	if _, err = destination(a, filepath.Join(event, "Prints")); err == nil {
		t.Fatal("不能导出到源目录")
	}
	must(t, a.save([]int{0, 1, 2}))
	target, err := destination(a, out)
	must(t, err)
	if err = a.export(target, func(Progress) {}); err == nil {
		t.Fatal("不能空导出")
	}
}

func TestSession(t *testing.T) {
	s := &server{host: "127.0.0.1:42761", secret: nonce()}
	for _, c := range []struct {
		host, origin, secret string
		code                 int
	}{
		{s.host, "http://" + s.host, s.secret, 200},
		{s.host, "http://" + s.host, "", 403},
		{s.host, "https://example.org", s.secret, 403},
		{"example.org", "http://" + s.host, s.secret, 403},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://"+c.host+"/api/current", strings.NewReader("{}"))
		req.Header.Set("X-Booth", c.secret)
		req.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, req)
		if w.Code != c.code {
			t.Fatal(w.Code)
		}
	}
}

func TestOrientation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.Set(0, 0, color.White)
	im := thumbnail(src, 6)
	if im.Bounds().Dx() != 1 || im.Bounds().Dy() != 3 {
		t.Fatal(im.Bounds())
	}
}

// Manual browser smoke test with disposable images and a scripted native picker.
func TestBrowserFixture(t *testing.T) {
	if os.Getenv("BOOTH_PREVIEW") != "1" {
		t.Skip("set BOOTH_PREVIEW=1 to launch")
	}
	event, store, out := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	s := &server{store: store, secret: nonce(), stop: cancel}
	root := filepath.Join(filepath.Dir(event), "Events")
	must(t, os.Mkdir(root, 0700))
	// Include a previous-day event and an empty valid event folder to verify all-date listing.
	yesterday := filepath.Join(root, "昨日活动")
	must(t, os.MkdirAll(filepath.Join(yesterday, "Prints"), 0700))
	sample, err := os.ReadFile(filepath.Join(event, "Prints", "001.jpg"))
	must(t, err)
	oldPhoto := filepath.Join(yesterday, "Prints", "old.jpg")
	must(t, os.WriteFile(oldPhoto, sample, 0600))
	prev := time.Now().Add(-36 * time.Hour)
	must(t, os.Chtimes(oldPhoto, prev, prev))
	must(t, os.MkdirAll(filepath.Join(root, "待拍活动", "Prints"), 0700))
	must(t, os.Rename(event, filepath.Join(root, filepath.Base(event))))
	temp := t.TempDir()
	second, _, _ := fixture(t)
	choices := []string{root, out, temp, out}
	s.picker = func() (string, error) {
		if len(choices) == 0 {
			return "", nil
		}
		choice := choices[0]
		choices = choices[1:]
		if choice == temp {
			// Model a second session appearing while the first is being reviewed.
			if err := os.Rename(second, filepath.Join(root, "第二场")); err != nil {
				return "", err
			}
		}
		return choice, nil
	}
	ts := httptest.NewUnstartedServer(nil)
	s.host = ts.Listener.Addr().String()
	ts.Config.Handler = s.handler()
	ts.Start()
	defer ts.Close()
	u, err := url.Parse(ts.URL)
	must(t, err)
	u.Fragment = s.secret
	fmt.Println(u.String())
	<-ctx.Done()
}
