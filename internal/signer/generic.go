// 来自Trae: 通用可配置签到器，按站点配置项构造请求并执行签到
package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"ptsignin/internal/model"
)

// GenericSigner 通用签到器，支持 GET/POST 访问签到页或接口，用正则判断结果 来自Trae
type GenericSigner struct {
	client *http.Client
}

// NewGenericSigner 构造通用签到器，复用传入的HTTP客户端 来自Trae
func NewGenericSigner(client *http.Client) *GenericSigner {
	return &GenericSigner{client: client}
}

// Match 通用签到器始终返回 false，仅作为兜底，不主动匹配 来自Trae
func (g *GenericSigner) Match(u string) bool {
	return false
}

// resolveURL 解析签到地址，相对地址则拼接站点基础URL 来自Trae
// signinURL 为空时默认返回 /attendance.php(多数 NexusPHP 站通用签到地址)
// 若该地址返回 404,Signin 方法会回退到首页模拟登录
func resolveURL(baseURL, signinURL string) (string, error) {
	// 未配置签到地址:默认用 /attendance.php(通用 NexusPHP 签到地址) 来自Trae
	if signinURL == "" {
		if baseURL == "" {
			return "", fmt.Errorf("未配置签到地址且站点URL为空")
		}
		return strings.TrimRight(baseURL, "/") + "/attendance.php", nil
	}
	// 已是绝对地址直接返回 来自Trae
	if strings.HasPrefix(signinURL, "http://") || strings.HasPrefix(signinURL, "https://") {
		return signinURL, nil
	}
	if baseURL == "" {
		return "", fmt.Errorf("签到地址为相对路径但未配置站点URL")
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("站点URL解析失败: %w", err)
	}
	ref, err := url.Parse(signinURL)
	if err != nil {
		return "", fmt.Errorf("签到地址解析失败: %w", err)
	}
	return base.ResolveReference(ref).String(), nil
}

// defaultSuccessPatterns 通用签到成功正则(未配置 success_regex 时使用) 来自Trae
// 统一提取各类奖励(魔力值/金元宝/水晶等),按信息量从大到小排序
var defaultSuccessPatterns = []string{
	`本次签到获得\s*\d+[^<，。]{0,20}`, // "本次签到获得 1000 个魔力值" 来自Trae
	`已连续签到\s*\d+\s*天`,             // "已连续签到 35 天" 来自Trae
	`获得\s*\d+\s*个?\s*[^<，。]{0,10}`, // "获得 1000 个魔力值" / "获得100金元宝" / "获得50水晶" 来自Trae
	`连续签到\s*\d+\s*天`,               // "连续签到 35 天" 来自Trae
	`签到成功[^<]{0,80}`,               // "签到成功"及后续文字 来自Trae
	`签到获得[^<]{0,80}`,               // "签到获得100魔力" 来自Trae
	`签到积分[^<]{0,80}`,               // "签到积分+100" 来自Trae
}

// defaultAlreadyPatterns 通用已签到正则(未配置 already_regex 时使用) 来自Trae
var defaultAlreadyPatterns = []string{
	`拒绝访问[^<]{0,10}已签到[^<]{0,30}`, // PTTime: "拒绝访问：已签到，无需再签" 来自Trae
	`无需再签[^<]{0,20}`,                 // PTTime: "无需再签" 来自Trae
	`今日已签到[^<]{0,40}`,
	`已经签到[^<]{0,40}`,
	`已签到[^<]{0,40}`,
	`重复签到[^<]{0,40}`,
}

// extractMatchText 用一组正则扫描HTML,返回第一个命中的匹配文本(去标签) 来自Trae
// 用于从签到页捕获"获得魔力"等结果文字
func extractMatchText(html string, patterns []string) string {
	for _, p := range patterns {
		if p == "" {
			continue
		}
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if m := re.FindString(html); m != "" {
			return strings.TrimSpace(m)
		}
	}
	return ""
}

// buildHeaders 构造请求头：UA/Cookie/Authorization/自定义头 来自Trae
func buildHeaders(site model.Site) http.Header {
	h := http.Header{}
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	h.Set("User-Agent", ua)
	h.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	h.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if site.URL != "" {
		h.Set("Referer", site.URL)
	}
	if site.Cookie != "" {
		h.Set("Cookie", site.Cookie)
	}
	if site.Token != "" {
		h.Set("Authorization", site.Token)
	}
	if site.SigninBody != "" && site.ContentType != "" {
		h.Set("Content-Type", site.ContentType)
	}
	// 合并额外自定义请求头 来自Trae
	if site.Headers != "" {
		var extra map[string]string
		if err := json.Unmarshal([]byte(site.Headers), &extra); err == nil {
			for k, v := range extra {
				h.Set(k, v)
			}
		}
	}
	return h
}

// Signin 执行通用签到流程 来自Trae
// SigninURL 为空时默认请求 /attendance.php;若返回 404 则回退首页模拟登录
// 未配置正则时使用内置默认正则捕获"签到成功""获得魔力"等文字
func (g *GenericSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	target, err := resolveURL(site.URL, site.SigninURL)
	if err != nil {
		return model.ResultError, err.Error(), err
	}
	method := strings.ToUpper(site.SigninMethod)
	if method == "" {
		method = "GET"
	}
	if method != "GET" && method != "POST" {
		method = "GET"
	}
	simulateLogin := site.SigninURL == "" // 是否为模拟登录模式(未配置签到地址) 来自Trae

	var body io.Reader
	if method == "POST" && site.SigninBody != "" {
		body = strings.NewReader(site.SigninBody)
	}

	// 第一次请求(默认 /attendance.php) 来自Trae
	text, statusCode, err := g.fetchPage(ctx, method, target, body, site)
	if err != nil {
		return model.ResultError, "请求失败: " + err.Error(), err
	}

	// 404 回退:/attendance.php 不存在时改访问首页模拟登录(保持Cookie活跃) 来自Trae
	if statusCode == 404 && simulateLogin && site.URL != "" {
		homepage := strings.TrimRight(site.URL, "/") + "/"
		if t2, s2, e2 := g.fetchPage(ctx, method, homepage, body, site); e2 == nil {
			text, statusCode = t2, s2
		}
	}

	statusOK := statusCode >= 200 && statusCode < 400

	// Cookie 失效检测:响应中含 login.php 跳转则视为未登录(对齐 MP) 来自Trae
	if detectLoginFailed(text) {
		return model.ResultFailed, "签到失败:Cookie已失效", nil
	}

	// 优先判断"今日已签到"，避免重复签到误判 来自Trae
	alreadyPatterns := []string{site.AlreadyRegex}
	if site.AlreadyRegex == "" {
		alreadyPatterns = defaultAlreadyPatterns
	}
	if hit := extractMatchText(text, alreadyPatterns); hit != "" {
		return model.ResultAlready, hit, nil
	}

	// 判断签到成功:优先用站点配置的正则,未配置则用默认正则捕获"获得魔力"等文字 来自Trae
	if site.SuccessRegex != "" {
		if re, err := regexp.Compile(site.SuccessRegex); err == nil {
			if re.MatchString(text) {
				// 尝试从页面提取更详细的结果文字(如"获得123魔力") 来自Trae
				if hit := extractMatchText(text, defaultSuccessPatterns); hit != "" {
					return model.ResultSuccess, hit, nil
				}
				return model.ResultSuccess, "签到成功", nil
			}
			return model.ResultFailed, fmt.Sprintf("签到失败(状态码%d，未命中成功标志)", statusCode), nil
		}
	}
	// 未配置自定义成功正则,使用默认正则捕获签到结果文字 来自Trae
	if hit := extractMatchText(text, defaultSuccessPatterns); hit != "" {
		return model.ResultSuccess, hit, nil
	}

	// 模拟登录模式:2xx 且无 login.php 即视为登录成功(保持Cookie活跃) 来自Trae
	if simulateLogin && statusOK {
		return model.ResultSuccess, "模拟登录成功", nil
	}
	// 未配置正则时，2xx 视为成功，否则失败 来自Trae
	if statusOK {
		return model.ResultSuccess, fmt.Sprintf("请求成功(状态码%d)", statusCode), nil
	}
	return model.ResultFailed, fmt.Sprintf("签到失败，状态码：%d", statusCode), nil
}

// fetchPage 发起 HTTP 请求并返回响应文本与状态码(读取上限2MB) 来自Trae
// 供 Signin 方法复用:首次请求 /attendance.php 与 404 回退首页共用此逻辑
func (g *GenericSigner) fetchPage(ctx context.Context, method, target string, body io.Reader, site model.Site) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return "", 0, err
	}
	req.Header = buildHeaders(site)
	resp, err := g.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", resp.StatusCode, err
	}
	return string(data), resp.StatusCode, nil
}
