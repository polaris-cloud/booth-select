package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

var folders = []string{"Prints", "Originals"}

type Photo struct {
	Path        string
	Size        int64
	Modified    string
	Digest      string
	Taken       string
	Orientation int
	Excluded    bool
	Problem     string
}

type Album struct {
	ID, Name, Revision string
	Photos             []Photo
	Missing, Changes   []string
	ByTime             map[string]bool
	source, record     string
}

func nonce() string {
	b := make([]byte, 20)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func key(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func canonical(path string) (string, error) {
	if path == "" {
		return "", errors.New("未选择目录")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func inside(parent, path string) bool {
	rel, err := filepath.Rel(strings.ToLower(parent), strings.ToLower(path))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func writeJSON(path string, data any) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".saving-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = json.NewEncoder(temp).Encode(data)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}

func digest(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// A broken metadata block must not prevent the rest of the event from opening.
func metadata(r io.Reader) (taken string, orientation int) {
	defer func() { _ = recover() }()
	x, err := exif.Decode(io.LimitReader(r, 1024*1024))
	if err != nil {
		return
	}
	if t, err := x.DateTime(); err == nil {
		taken = t.Format(time.DateTime)
	}
	if tag, err := x.Get(exif.Orientation); err == nil {
		orientation, _ = tag.Int(0)
	}
	return
}

func regular(root *os.Root, path string) (*os.File, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("只允许普通文件")
	}
	return root.Open(path)
}

// The animation control chunk in APNG precedes the first image data chunk.
func animatedPNG(f *os.File) bool {
	var buf [8]byte
	if _, err := io.ReadFull(f, buf[:]); err != nil || string(buf[:]) != "\x89PNG\r\n\x1a\n" {
		return false
	}
	for {
		if _, err := io.ReadFull(f, buf[:]); err != nil {
			return false
		}
		switch string(buf[4:]) {
		case "acTL":
			return true
		case "IDAT", "IEND":
			return false
		}
		if _, err := f.Seek(int64(binary.BigEndian.Uint32(buf[:4]))+4, io.SeekCurrent); err != nil {
			return false
		}
	}
}

func inspect(root *os.Root, path string) Photo {
	p := Photo{Path: path, Problem: "无法读取"}
	f, err := regular(root, path)
	if err != nil {
		return p
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return p
	}
	p.Size = info.Size()
	p.Modified = info.ModTime().UTC().Format(time.RFC3339Nano)
	if animatedPNG(f) {
		return Photo{}
	}
	if _, err = f.Seek(0, 0); err != nil {
		return p
	}
	p.Digest, err = digest(f)
	if err != nil {
		return p
	}
	p.Problem = ""
	if _, err = f.Seek(0, 0); err == nil {
		p.Taken, p.Orientation = metadata(f)
		if err = checkHeader(f); err != nil {
			p.Problem = err.Error()
		}
	}
	return p
}

func scan(dir, store string) (*Album, error) {
	path, err := canonical(dir)
	if err != nil {
		return nil, err
	}
	if inside(path, store) || inside(store, path) {
		return nil, errors.New("请将活动目录与程序数据分开")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	a := &Album{ID: nonce(), Revision: nonce(), Name: filepath.Base(path), source: path, record: filepath.Join(store, key(path)+".json"), Photos: []Photo{}, ByTime: map[string]bool{}}
	for _, dir := range folders {
		info, err := root.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			a.Missing = append(a.Missing, dir)
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s 必须是普通文件夹，不能使用链接", dir)
		}
		d, err := root.Open(dir)
		if err != nil {
			return nil, err
		}
		files, err := d.ReadDir(-1)
		d.Close()
		if err != nil {
			return nil, err
		}
		start := len(a.Photos)
		timed := true
		for _, item := range files {
			name := item.Name()
			if !item.Type().IsRegular() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") {
				continue
			}
			switch strings.ToLower(filepath.Ext(name)) {
			case ".jpg", ".jpeg", ".png":
				p := inspect(root, dir+"/"+name)
				if p.Path == "" {
					continue
				}
				timed = timed && p.Taken != ""
				a.Photos = append(a.Photos, p)
			}
		}
		a.ByTime[dir] = timed && len(a.Photos) > start
		slices.SortFunc(a.Photos[start:], func(x, y Photo) int {
			if timed && x.Taken != y.Taken {
				return strings.Compare(x.Taken, y.Taken)
			}
			return strings.Compare(x.Path, y.Path)
		})
	}
	if len(a.Missing) == 2 {
		return nil, errors.New("没有找到 Prints 或 Originals，请选择活动根目录")
	}
	return a, nil
}

func (a *Album) reconcile(previous []Photo) {
	old := map[string]Photo{}
	for _, p := range previous {
		old[p.Path] = p
	}
	for i, p := range a.Photos {
		prev, ok := old[p.Path]
		switch {
		case !ok:
			a.Changes = append(a.Changes, "新增 · "+p.Path)
		case p.Digest != prev.Digest || p.Size != prev.Size || p.Modified != prev.Modified:
			a.Changes = append(a.Changes, "已变化 · "+p.Path)
		default:
			a.Photos[i].Excluded = prev.Excluded
		}
		delete(old, p.Path)
	}
	for name := range old {
		a.Changes = append(a.Changes, "缺失 · "+name)
	}
	slices.Sort(a.Changes)
}

func loadAlbum(dir, store string) (*Album, error) {
	a, err := scan(dir, store)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(a.record)
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	var previous []Photo
	if json.Unmarshal(data, &previous) != nil {
		return nil, errors.New("选片记录损坏，已停止覆盖，请检查本机数据目录")
	}
	a.reconcile(previous)
	return a, nil
}

func (a *Album) save(excluded []int) error {
	next := slices.Clone(a.Photos)
	for i := range next {
		next[i].Excluded = false
	}
	for _, i := range excluded {
		if i < 0 || i >= len(next) {
			return errors.New("照片编号无效")
		}
		next[i].Excluded = true
	}
	if err := writeJSON(a.record, next); err != nil {
		return err
	}
	a.Photos = next
	a.Revision = nonce()
	a.Changes = nil
	return nil
}
