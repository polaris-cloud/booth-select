package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// Override with -X main.version=vX.Y.Z when cutting a release.
var version = "v0.2.0-dev"

const releaseAPI = "https://api.github.com/repos/polaris-cloud/booth-select/releases/latest"

type Update struct {
	Current, Latest, Message string
	Available                bool
}

func checkRelease(ctx context.Context, transport http.RoundTripper, token string) Update {
	result := Update{Current: version}
	if token == "" {
		result.Message = "私有仓库需要配置只读访问凭据"
		return result
	}
	client := http.Client{Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI, nil)
	if err != nil {
		result.Message = "无法创建更新请求"
		return result
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := client.Do(req)
	if err != nil {
		result.Message = "无法连接 GitHub，请稍后重试"
		return result
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound:
		result.Message = "暂无正式版本或没有仓库读取权限"
		return result
	case http.StatusUnauthorized, http.StatusForbidden:
		result.Message = "无法访问发布页，请检查只读权限或稍后重试"
		return result
	case http.StatusOK:
	default:
		result.Message = "暂时无法检查版本"
		return result
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release) != nil || release.Draft || release.Prerelease {
		result.Message = "未获取到有效的正式版本"
		return result
	}
	latest := "v" + strings.TrimPrefix(release.Tag, "v")
	if !semver.IsValid(latest) || semver.Prerelease(latest) != "" || !semver.IsValid(version) {
		result.Message = "无法比较版本号"
		return result
	}
	result.Latest = latest
	result.Available = semver.Compare(latest, version) > 0
	if result.Available {
		result.Message = "发现新版本 " + latest
	} else {
		result.Message = "当前已是最新版本"
	}
	return result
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
