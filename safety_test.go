package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFinalVerification(t *testing.T) {
	event, store, out := fixture(t)
	a, err := loadAlbum(event, store)
	must(t, err)
	target, err := destination(a, out)
	must(t, err)
	stage, err := stageFor(a, target, a.Photos)
	must(t, err)
	err = a.export(target, func(p Progress) {
		if p.Phase == "复查源文件" {
			must(t, os.WriteFile(filepath.Join(stage, "Prints", "001.jpg"), []byte("changed"), 0600))
		}
	})
	if err == nil {
		t.Fatal("未发现导出前副本被替换")
	}
	if _, err = os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("未经验证的副本已发布")
	}
}

func TestIndependentConfirmations(t *testing.T) {
	event, store, out := fixture(t)
	a, err := loadAlbum(event, store)
	must(t, err)
	s := &server{album: a, picker: func() (string, error) { return out, nil }}
	req := request{ID: a.ID, Revision: a.Revision}
	_, err = s.action("current", request{})
	must(t, err)
	path, err := s.action("destination", req)
	must(t, err)
	req.Target = path.(string)
	s.picker = func() (string, error) { return filepath.Dir(out), nil }
	_, err = s.action("destination", req)
	must(t, err)
	if _, err = s.action("export", req); err == nil {
		t.Fatal("确认内容与导出位置不一致")
	}
	req.Excluded = []int{0}
	_, err = s.action("save", req)
	must(t, err)
	if _, err = s.action("save", req); err == nil {
		t.Fatal("过期的保存不能覆盖进度")
	}
}

func TestSingleInstance(t *testing.T) {
	name := filepath.Join(t.TempDir(), "instance.lock")
	f, err := os.Create(name)
	must(t, err)
	defer f.Close()
	must(t, lockFile(f))
	g, err := os.OpenFile(name, os.O_RDWR, 0600)
	must(t, err)
	defer g.Close()
	if lockFile(g) == nil {
		t.Fatal("同时写入进度目录")
	}
}

func TestAnimatedPNG(t *testing.T) {
	event, store, _ := fixture(t)
	fake := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x08acTL")
	must(t, os.WriteFile(filepath.Join(event, "Prints", "motion.png"), fake, 0600))
	a, err := loadAlbum(event, store)
	must(t, err)
	if len(a.Photos) != 9 {
		t.Fatal("不应包含动画")
	}
}
