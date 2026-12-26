package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// Override with -X main.version=vX.Y.Z when cutting a release.
var version = "v0.2.0-dev"

const (
	releaseAPI         = "https://api.github.com/repos/polaris-cloud/booth-select/releases/latest"
	releaseAssetPrefix = "https://api.github.com/repos/polaris-cloud/booth-select/releases/assets/"
	releaseAssetName   = "BoothSelect.exe"
	releaseSumName     = "SHA256SUMS.txt"
	maxUpdateBytes     = 100 << 20
)

type Update struct {
	Current, Latest, Message string
	Available, CanApply      bool
}

type releaseInfo struct {
	Tag        string `json:"tag_name"`
	Draft      bool
	Prerelease bool
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"assets"`
}

func selfUpdateSupported() bool { return runtime.GOOS == "windows" }

func fetchRelease(ctx context.Context, transport http.RoundTripper, token string) (releaseInfo, string) {
	var release releaseInfo
	client := http.Client{Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI, nil)
	if err != nil {
		return release, "无法创建更新请求"
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "BoothSelect/"+version)
	res, err := client.Do(req)
	if err != nil {
		return release, "无法连接 GitHub，请稍后重试"
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound:
		return release, "暂无正式版本"
	case http.StatusUnauthorized, http.StatusForbidden:
		return release, "暂时无法访问发布页（可能受限于接口配额），请稍后重试"
	case http.StatusOK:
	default:
		return release, "暂时无法检查版本"
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release) != nil || release.Draft || release.Prerelease {
		return release, "未获取到有效的正式版本"
	}
	return release, ""
}

func checkRelease(ctx context.Context, transport http.RoundTripper, token string) Update {
	result := Update{Current: version}
	release, errMsg := fetchRelease(ctx, transport, token)
	if errMsg != "" {
		result.Message = errMsg
		return result
	}
	latest := "v" + strings.TrimPrefix(release.Tag, "v")
	if !semver.IsValid(latest) || semver.Prerelease(latest) != "" || !semver.IsValid(version) {
		result.Message = "无法比较版本号"
		return result
	}
	result.Latest = latest
	result.Available = semver.Compare(latest, version) > 0
	result.CanApply = result.Available && selfUpdateSupported()
	if result.Available {
		result.Message = "发现新版本 " + latest
	} else {
		result.Message = "当前已是最新版本"
	}
	return result
}

func trustedAssetHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "githubusercontent.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

func downloadAsset(ctx context.Context, transport http.RoundTripper, token, assetURL string, limit int64, dst io.Writer) error {
	if !strings.HasPrefix(assetURL, releaseAssetPrefix) {
		return errors.New("发布资产地址无效")
	}
	client := http.Client{Timeout: 2 * time.Minute, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return errors.New("无法创建下载请求")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "BoothSelect/"+version)
	res, err := client.Do(req)
	if err != nil {
		return errors.New("下载更新失败，请检查网络连接")
	}
	if res.StatusCode == http.StatusFound || res.StatusCode == http.StatusTemporaryRedirect || res.StatusCode == http.StatusMovedPermanently || res.StatusCode == http.StatusSeeOther {
		loc := res.Header.Get("Location")
		res.Body.Close()
		if !trustedAssetHost(loc) {
			return errors.New("发布文件重定向地址不受信任")
		}
		// Never forward the GitHub API token to the signed object storage host.
		req2, err := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
		if err != nil {
			return errors.New("无法创建下载请求")
		}
		req2.Header.Set("User-Agent", "BoothSelect/"+version)
		res, err = client.Do(req2)
		if err != nil {
			return errors.New("下载更新失败，请检查网络连接")
		}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新失败（HTTP %d）", res.StatusCode)
	}
	n, err := io.Copy(dst, io.LimitReader(res.Body, limit+1))
	if err != nil {
		return errors.New("保存更新文件失败")
	}
	if n > limit {
		return errors.New("更新文件超出大小限制")
	}
	return nil
}

func parseChecksum(text, filename string) string {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		if name == filename && len(sum) == 64 {
			if _, err := hex.DecodeString(sum); err == nil {
				return sum
			}
		}
	}
	return ""
}

func stageUpdate(ctx context.Context, transport http.RoundTripper, token, exePath string) (string, string, error) {
	release, errMsg := fetchRelease(ctx, transport, token)
	if errMsg != "" {
		return "", "", errors.New(errMsg)
	}
	latest := "v" + strings.TrimPrefix(release.Tag, "v")
	if !semver.IsValid(latest) || semver.Prerelease(latest) != "" || !semver.IsValid(version) {
		return "", "", errors.New("无法比较版本号")
	}
	if semver.Compare(latest, version) <= 0 {
		return "", "", errors.New("当前已是最新版本")
	}
	var exeURL, sumURL string
	for _, a := range release.Assets {
		switch a.Name {
		case releaseAssetName:
			exeURL = a.URL
		case releaseSumName:
			sumURL = a.URL
		}
	}
	if exeURL == "" || sumURL == "" {
		return "", "", fmt.Errorf("发布 %s 缺少程序文件或校验清单", latest)
	}
	var sumBuf strings.Builder
	if err := downloadAsset(ctx, transport, token, sumURL, 64<<10, &sumBuf); err != nil {
		return "", "", err
	}
	expected := parseChecksum(sumBuf.String(), releaseAssetName)
	if expected == "" {
		return "", "", errors.New("校验清单中未找到有效的 BoothSelect.exe 摘要")
	}
	tmp, err := os.CreateTemp(filepath.Dir(exePath), ".boothselect-update-*")
	if err != nil {
		return "", "", errors.New("无法在程序目录写入临时更新文件，请检查目录权限")
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmpPath)
		}
	}()
	h := sha256.New()
	err = downloadAsset(ctx, transport, token, exeURL, maxUpdateBytes, io.MultiWriter(tmp, h))
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return "", "", err
	}
	if closeErr != nil {
		return "", "", errors.New("无法保存更新文件")
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return "", "", errors.New("更新文件 SHA256 校验失败，已保留原版本")
	}
	ok = true
	return latest, tmpPath, nil
}

func replaceExecutable(exePath, tmpPath string) error {
	oldPath := exePath + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(tmpPath)
		return errors.New("无法备份当前程序文件，请检查目录权限")
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		_ = os.Remove(tmpPath)
		return errors.New("无法替换为新版本，已自动恢复原版本")
	}
	return nil
}

func cleanupBackup(exePath string) {
	if exePath != "" {
		_ = os.Remove(exePath + ".old")
	}
}

func applyUpdate(ctx context.Context, transport http.RoundTripper, token, exePath string) (string, error) {
	latest, tmpPath, err := stageUpdate(ctx, transport, token, exePath)
	if err != nil {
		return "", err
	}
	if err := replaceExecutable(exePath, tmpPath); err != nil {
		return "", err
	}
	return latest, nil
}

// Keep network I/O outside the album lock. No local paths or activity data leave the machine.
func (s *server) updateStatus(ctx context.Context) Update {
	s.mu.Lock()
	enabled := s.settings.AutoCheck
	s.mu.Unlock()
	if !enabled {
		return Update{Current: version, Message: "自动检查已关闭"}
	}
	return checkRelease(ctx, http.DefaultTransport, os.Getenv("BOOTHSELECT_GITHUB_TOKEN"))
}

func (s *server) installUpdate(ctx context.Context) (string, error) {
	if !selfUpdateSupported() {
		return "", errors.New("自动更新仅支持 Windows 正式程序，请前往发布页手动替换")
	}
	exePath, err := os.Executable()
	if err != nil {
		return "", errors.New("无法定位当前程序路径")
	}
	exePath, err = canonical(exePath)
	if err != nil {
		return "", errors.New("无法定位当前程序路径")
	}
	latest, err := applyUpdate(ctx, http.DefaultTransport, os.Getenv("BOOTHSELECT_GITHUB_TOKEN"), exePath)
	if err != nil {
		return "", err
	}
	s.relaunch = exePath
	s.stop()
	return latest, nil
}
