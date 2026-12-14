package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Settings struct {
	Root      string
	Output    string
	AutoCheck bool
}

func readSettings(store string) (Settings, error) {
	data, err := os.ReadFile(filepath.Join(store, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var cfg Settings
	if json.Unmarshal(data, &cfg) != nil {
		return Settings{}, errors.New("本机设置文件损坏，请先备份并移走 settings.json")
	}
	return cfg, nil
}

func (s *server) configure(op string, req request) (Settings, error) {
	cfg := s.settings
	switch op {
	case "toggle-updates":
		cfg.AutoCheck = req.Enabled
	case "root", "output":
		path := ""
		if !req.Clear {
			picked, err := s.picker()
			if err != nil || picked == "" {
				return cfg, err
			}
			path, err = canonical(picked)
			if err != nil {
				return cfg, err
			}
			info, err := os.Stat(path)
			if err != nil {
				return cfg, err
			}
			if !info.IsDir() || inside(s.store, path) {
				return cfg, errors.New("请选择程序数据目录外的文件夹")
			}
			if op == "root" {
				for _, dir := range folders {
					if st, err := os.Stat(filepath.Join(path, dir)); err == nil && st.IsDir() {
						return cfg, errors.New("这是单场活动，请选择包含多个活动文件夹的上一级目录")
					}
				}
			} else if s.album != nil && inside(s.album.source, path) {
				return cfg, errors.New("保存位置不能在当前活动文件夹内")
			}
		}
		if op == "root" {
			cfg.Root = path
		} else {
			cfg.Output = path
		}
		if cfg.Root != "" && cfg.Output != "" && inside(cfg.Root, cfg.Output) {
			return s.settings, errors.New("默认交付位置请选择活动根目录以外的文件夹")
		}
	}
	if cfg != s.settings {
		if err := writeJSON(filepath.Join(s.store, "settings.json"), cfg); err != nil {
			return s.settings, err
		}
		if cfg.Root != s.settings.Root {
			s.events = nil
			s.target = ""
		}
		if cfg.Output != s.settings.Output {
			s.target = ""
		}
		s.settings = cfg
	}
	return cfg, nil
}

func (s *server) defaultDestination(a *Album) (string, error) {
	if s.settings.Output == "" {
		return "", nil
	}
	resolved, err := canonical(s.settings.Output)
	if err != nil || resolved != s.settings.Output {
		return "", errors.New("默认交付位置不可用，请检查磁盘或另选位置")
	}
	return s.deliveryPath(a, resolved)
}

func (s *server) deliveryPath(a *Album, parent string) (string, error) {
	target, err := destination(a, parent)
	if err != nil {
		return "", err
	}
	if s.settings.Root != "" && inside(s.settings.Root, target) {
		return "", errors.New("交付位置不能在活动根目录内，请另选位置")
	}
	return target, nil
}
