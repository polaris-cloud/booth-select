package main

import (
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

func createdAt(info os.FileInfo) time.Time { return info.ModTime() }

func publish(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
func browser(url string) error   { return exec.Command("xdg-open", url).Start() }
func chooseDir() (string, error) { return runPicker("zenity", "--file-selection", "--directory") }
