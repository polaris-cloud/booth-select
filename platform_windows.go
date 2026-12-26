package main

import (
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func createdAt(info os.FileInfo) time.Time {
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		if ns := data.CreationTime.Nanoseconds(); ns > 0 {
			return time.Unix(0, ns)
		}
	}
	return info.ModTime()
}

func lockFile(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

func space(path string) (uint64, error) {
	dir, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(dir, &free, nil, nil)
	return free, err
}
func publish(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFile(from, to)
}
func browser(url string) error {
	ptr, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, ptr, nil, nil, windows.SW_SHOWNORMAL)
}
func hidePickerConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
func startupError(err error) {
	body, _ := windows.UTF16PtrFromString(err.Error())
	title, _ := windows.UTF16PtrFromString("BoothSelect 启动失败")
	windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONERROR)
}
func chooseDir() (string, error) {
	return runPicker("powershell.exe", "-NoProfile", "-STA", "-Command", `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$d=New-Object Windows.Forms.FolderBrowserDialog
$d.ShowNewFolderButton=$false
$owner=New-Object Windows.Forms.Form
$owner.TopMost=$true
try {if($d.ShowDialog($owner) -eq 'OK'){[Console]::Write($d.SelectedPath)}} finally {$d.Dispose();$owner.Dispose()}
`)
}
