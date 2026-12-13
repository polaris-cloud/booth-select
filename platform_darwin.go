package main

import (
	"golang.org/x/sys/unix"
	"os/exec"
)

func publish(from, to string) error { return unix.RenamexNp(from, to, unix.RENAME_EXCL) }
func browser(url string) error      { return exec.Command("open", url).Start() }
func chooseDir() (string, error) {
	return runPicker("osascript", "-e", `try
return POSIX path of (choose folder)
on error number -128
return ""
end try`)
}
