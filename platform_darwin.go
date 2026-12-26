package main

import (
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func createdAt(info os.FileInfo) time.Time {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Birthtimespec.Sec > 0 {
		return time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
	}
	return info.ModTime()
}

func publish(from, to string) error { return unix.RenamexNp(from, to, unix.RENAME_EXCL) }
func browser(url string) error      { return exec.Command("open", url).Start() }
func chooseDir() (string, error) {
	return runPicker("osascript", "-e", `try
return POSIX path of (choose folder)
on error number -128
return ""
end try`)
}
