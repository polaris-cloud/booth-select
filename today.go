package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Event struct {
	Key, Name         string
	Created, Latest   string
	CreatedAt         int64
	LatestAt          int64
	Count             int
	Prints, Originals int
	info              os.FileInfo
	valid             bool
}

var exportedName = regexp.MustCompile(`-交付(-[0-9]+)?$`)

func isPicture(item os.DirEntry) bool {
	name := item.Name()
	if !item.Type().IsRegular() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png":
		return true
	}
	return false
}

// Inspect all candidate event folders containing Prints or Originals and filter animated PNGs.
// Hash only after choosing an event.
func inspectEvent(root *os.Root, name string, loc *time.Location) (Event, error) {
	var event Event
	info, err := root.Lstat(name)
	if err != nil {
		return event, err
	}
	if !info.IsDir() {
		return event, nil
	}
	event.info = info
	event.Name = name
	created := createdAt(info).In(loc)
	event.Created = created.Format(time.DateTime)
	event.CreatedAt = created.UnixMilli()
	for _, folder := range folders {
		sub := filepath.Join(name, folder)
		di, err := root.Lstat(sub)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return event, err
		}
		if !di.IsDir() {
			continue
		}
		event.valid = true
		dir, err := root.Open(sub)
		if err != nil {
			return event, err
		}
		entries, err := dir.ReadDir(-1)
		dir.Close()
		if err != nil {
			return event, err
		}
		for _, entry := range entries {
			if !isPicture(entry) {
				continue
			}
			st, err := entry.Info()
			if err != nil {
				return event, err
			}
			if !st.Mode().IsRegular() {
				continue
			}
			if strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
				f, err := regular(root, filepath.Join(sub, entry.Name()))
				if err != nil {
					return event, err
				}
				animated := animatedPNG(f)
				f.Close()
				if animated {
					continue
				}
			}
			event.Count++
			if folder == "Prints" {
				event.Prints++
			} else {
				event.Originals++
			}
			modified := st.ModTime().In(loc)
			if ts := modified.UnixMilli(); ts > event.LatestAt {
				event.LatestAt = ts
				event.Latest = modified.Format(time.DateTime)
			}
		}
	}
	return event, nil
}

func configuredRoot(path string) (*os.Root, error) {
	dir, err := canonical(path)
	if err != nil || dir != path {
		return nil, errors.New("活动根目录不可用，请检查磁盘或重新设置")
	}
	return os.OpenRoot(dir)
}

func (s *server) discover(now time.Time) ([]Event, error) {
	s.events = nil
	events := []Event{}
	base := s.settings.Root
	if base == "" {
		return events, nil
	}
	root, err := configuredRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return nil, err
	}
	loc := now.Location()
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") || exportedName.MatchString(name) {
			continue
		}
		event, err := inspectEvent(root, name, loc)
		if err != nil {
			return nil, fmt.Errorf("无法核对 %s，请手动选择活动：%w", name, err)
		}
		if event.valid {
			event.Key = nonce()
			events = append(events, event)
		}
	}
	slices.SortFunc(events, func(a, b Event) int {
		if c := cmp.Compare(b.CreatedAt, a.CreatedAt); c != 0 {
			return c
		}
		if c := cmp.Compare(b.LatestAt, a.LatestAt); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	s.events = events
	return events, nil
}

// Reject stale lists, moved folders, and links introduced after discovery.
func (s *server) eventPath(key string, now time.Time) (string, error) {
	for _, event := range s.events {
		if event.Key != key {
			continue
		}
		base := s.settings.Root
		root, err := configuredRoot(base)
		if err != nil {
			return "", err
		}
		defer root.Close()
		fresh, err := inspectEvent(root, event.Name, now.Location())
		if err != nil || !fresh.valid || !os.SameFile(event.info, fresh.info) {
			break
		}
		path := filepath.Join(base, event.Name)
		if real, err := canonical(path); err == nil && real == path {
			return path, nil
		}
		break
	}
	return "", errors.New("活动列表已变化，请刷新后再试")
}
