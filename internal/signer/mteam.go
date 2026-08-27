// 来自Trae: m-team(馒头) 签到器——API+Token 模式，无验证码，调用 updateLastBrowse 模拟登录刷新访问时间
// 参考 MoviePilot-Plugins/autosignin/sites/mteam.py 实现
package signer

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"ptsignin/internal/model"
)

// MTorrentSigner m-team 签到器：匹配 m-team/mteam 域名，走 api.{域名}/api/member/updateLastBrowse 来自Trae
type MTorrentSigner struct {
	client *http.Client
}

// NewMTorrent 构造 m-team 签到器，复用引擎的 HTTP 客户端 来自Trae
func NewMTorrent(client *http.Client) *MTorrentSigner {
	return &MTorrentSigner{client: client}
}

// Match 当站点主机名含 m-team 或 mteam 时由本签到器处理(对齐插件 site_url="m-team" 的判断) 来自Trae
func (m *MTorrentSigner) Match(u string) bool {
	host := strings.ToLower(hostOf(u))
	return strings.Contains(host, "m-team") || strings.Contains(host, "mteam")
}

// Signin 执行 m-team 模拟登录：POST api.{注册域}/api/member/updateLastBrowse，携带 Authorization=Token 来自Trae
func (m *MTorrentSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	// 馒头无传统签到，靠 Token 调 API 更新访问时间；未配置 Token 则无法进行 来自Trae
	if strings.TrimSpace(site.Token) == "" {
		return model.ResultError, "m-team 未配置 Token，无法模拟登录", nil
	}
	host := registeredDomain(hostOf(site.URL))
	if host == "" {
		return model.ResultError, "m-team 站点URL解析失败", nil
	}
	// 插件逻辑：POST https://api.{domain}/api/member/updateLastBrowse 来自Trae
	apiURL := "https://api." + host + "/api/member/updateLastBrowse"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, nil)
	if err != nil {
		return model.ResultError, "构造请求失败: " + err.Error(), err
	}
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	referer := strings.TrimRight(site.URL, "/") + "/index"
	req.Header.Set("Authorization", site.Token)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", referer)

	resp, err := m.client.Do(req)
	if err != nil {
		return model.ResultError, "m-team 请求失败: " + err.Error(), err
	}
	defer resp.Body.Close()
	// 读取并丢弃响应体，避免连接复用问题 来自Trae
	readAndDiscard(resp)

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return model.ResultSuccess, "m-team 模拟登录成功", nil
	}
	return model.ResultFailed, fmt.Sprintf("m-team 模拟登录失败(状态码%d)", resp.StatusCode), nil
}
