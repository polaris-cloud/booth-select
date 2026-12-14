package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Progress struct {
	Phase, File string
	Done, Total int
}

type Reporter func(Progress)

func destination(a *Album, parent string) (string, error) {
	dir, err := canonical(parent)
	if err != nil {
		return "", err
	}
	if inside(a.source, dir) || inside(filepath.Dir(a.record), dir) {
		return "", errors.New("请选择活动目录和程序数据目录以外的位置")
	}
	name := a.Name + "-交付"
	for n := 1; n <= 1000; n++ {
		candidate := filepath.Join(dir, name)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
		name = fmt.Sprintf("%s-交付-%d", a.Name, n+1)
	}
	return "", errors.New("目录重名过多，请另选位置")
}

// Rebuild the inventory without relying on mtime, including previously excluded files.
func (a *Album) unchanged() error {
	fresh, err := scan(a.source, filepath.Dir(a.record))
	if err != nil {
		return err
	}
	fresh.reconcile(a.Photos)
	if len(fresh.Changes) > 0 {
		return fmt.Errorf("来源已更改，请重新扫描并核对：%s", strings.Join(fresh.Changes, "、"))
	}
	return nil
}

func validateFile(source *os.Root, p Photo) error {
	slots <- struct{}{}
	defer func() { <-slots }()
	f, err := regular(source, p.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = decode(f)
	return err
}

func verify(root *os.Root, p Photo) error {
	f, err := regular(root, p.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	sum, err := digest(f)
	if err != nil {
		return err
	}
	if sum != p.Digest {
		return errors.New("内容校验失败")
	}
	return nil
}

// A random staging directory belongs only to the saved task for this exact manifest.
func stageFor(a *Album, target string, keep []Photo) (string, error) {
	manifest, err := json.Marshal(keep)
	if err != nil {
		return "", err
	}
	record := a.record + "." + key(target+string(manifest)) + ".job"
	parent := filepath.Dir(target)
	data, err := os.ReadFile(record)
	if err == nil {
		name := string(data)
		if !strings.HasPrefix(name, ".boothselect-") || name != filepath.Base(name) {
			return "", errors.New("临时任务记录无效")
		}
		stage := filepath.Join(parent, name)
		info, e := os.Lstat(stage)
		if e == nil && info.IsDir() {
			return stage, nil
		}
		if !errors.Is(e, os.ErrNotExist) {
			return "", errors.New("临时目录已变化，请另选位置")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".boothselect-*")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(record, []byte(filepath.Base(stage)), 0600); err != nil {
		return "", err
	}
	return stage, nil
}

func inventory(root *os.Root, files []Photo) error {
	allowed := map[string]bool{".": true}
	for _, p := range files {
		allowed[p.Path] = true
		allowed[filepath.ToSlash(filepath.Dir(p.Path))] = true
	}
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !allowed[name] || d.Type()&os.ModeSymlink != 0 ||
			d.IsDir() == strings.Contains(name, "/") {
			return fmt.Errorf("临时目录含意外项目 %s，请另选位置", name)
		}
		return nil
	})
}

func copyPhoto(source, out *os.Root, p Photo) error {
	if err := out.MkdirAll(filepath.Dir(p.Path), 0700); err != nil {
		return err
	}
	src, err := regular(source, p.Path)
	if err != nil {
		return err
	}
	defer src.Close()
	dest, err := out.OpenFile(p.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dest, src)
	if err == nil {
		err = dest.Sync()
	}
	closeErr := dest.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func fill(stage string, source *os.Root, files []Photo, report Reporter) error {
	out, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer out.Close()
	if err = inventory(out, files); err != nil {
		return err
	}
	var pending []Photo
	var needed uint64
	for _, p := range files {
		if err = verify(out, p); err == nil {
			continue
		}
		// Never truncate a file in place. A partial copy may have other hard links.
		if !errors.Is(err, os.ErrNotExist) {
			if err = out.Remove(p.Path); err != nil {
				return err
			}
		}
		pending = append(pending, p)
		needed += uint64(p.Size)
	}
	free, err := space(stage)
	if err != nil {
		return err
	}
	if free < needed {
		return errors.New("目标磁盘剩余空间不足")
	}
	for i, p := range pending {
		report(Progress{"复制中", p.Path, len(files) - len(pending) + i, len(files)})
		if err = copyPhoto(source, out, p); err != nil {
			return fmt.Errorf("%s 复制失败：%w", p.Path, err)
		}
	}
	return nil
}

func verifyStage(stage string, files []Photo, report Reporter) error {
	out, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer out.Close()
	if err = inventory(out, files); err != nil {
		return err
	}
	for i, p := range files {
		report(Progress{"核对副本", p.Path, i, len(files)})
		if err = verify(out, p); err != nil {
			return fmt.Errorf("%s：%w", p.Path, err)
		}
	}
	return inventory(out, files)
}

func (a *Album) export(target string, report Reporter) error {
	if target == "" || len(a.Changes) > 0 {
		return errors.New("请先完成清单确认")
	}
	parent := filepath.Dir(target)
	actual, err := destination(a, parent)
	if err != nil {
		return err
	}
	if actual != target {
		return errors.New("目标目录已变化，请重新选择")
	}
	var keep []Photo
	for _, p := range a.Photos {
		if !p.Excluded {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return errors.New("没有可交付的图片")
	}
	report(Progress{Phase: "核对源文件", Total: len(keep)})
	if err = a.unchanged(); err != nil {
		return err
	}
	root, err := os.OpenRoot(a.source)
	if err != nil {
		return err
	}
	defer root.Close()
	var failed []string
	for i, p := range keep {
		report(Progress{"检查可读性", p.Path, i, len(keep)})
		if err = validateFile(root, p); err != nil {
			failed = append(failed, p.Path)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("以下图片无法解码，请修复后重新扫描或手动排除：%s", strings.Join(failed, "、"))
	}
	stage, err := stageFor(a, target, keep)
	if err != nil {
		return err
	}
	if err = fill(stage, root, keep, report); err != nil {
		return err
	}
	report(Progress{"复查源文件", "", len(keep), len(keep)})
	if err = a.unchanged(); err != nil {
		return err
	}
	if err = verifyStage(stage, keep, report); err != nil {
		return err
	}
	if err = publish(stage, target); err != nil {
		return fmt.Errorf("未能生成交付目录，请检查目标是否被占用：%w", err)
	}
	report(Progress{"已完成", "", len(keep), len(keep)})
	return nil
}
