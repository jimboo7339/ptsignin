// 来自Trae: 签到器共用的 URL/主机名解析与 HTTP 辅助函数
// 各专用签到器复用这些辅助,避免重复实现 GET/POST/csrf 提取/cookie 合并等逻辑
package signer

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"ptsignin/internal/model"
)

// hostOf 从原始 URL 提取主机名(去掉端口与协议)，用于站点匹配 来自Trae
func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Hostname()
}

// registeredDomain 取主机名的"注册域"(最后两段)，如 mirror.m-team.org -> m-team.org 来自Trae
// 说明：未接入 Public Suffix List，对 .com.cn 等多段顶级域可能不准；
// 但 m-team/HDSky 等常见 PT 站使用 .org/.me/.com，该简化实现满足需求 来自Trae
func registeredDomain(host string) string {
	host = strings.TrimPrefix(host, "www.")
	if host == "" {
		return ""
	}
	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return host
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// readAndDiscard 读取并丢弃响应体，确保连接可复用(连接池要求读尽body后再close) 来自Trae
func readAndDiscard(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8*1024*1024))
}

// ---------- HTTP 请求辅助 ----------

// httpGet 带 Cookie/UA/Referer 发起 GET,返回响应体文本、合并后的 Cookie、状态码 来自Trae
// extraHeaders 可追加自定义头(如 Accept: application/json)
// 返回的 mergedCookie 为"原cookie + 响应 Set-Cookie 合并"的结果,供后续请求复用(NexusPHP 签到常需首页新cookie)
func httpGet(client *http.Client, target, cookie, ua, referer string, extraHeaders map[string]string) (string, string, int, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return "", "", 0, err
	}
	setCommonHeaders(req, cookie, ua, referer, extraHeaders)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", "", resp.StatusCode, err
	}
	merged := mergeCookies(cookie, resp)
	return string(data), merged, resp.StatusCode, nil
}

// httpPostForm 提交表单 POST(application/x-www-form-urlencoded) 来自Trae
// 返回响应体文本、合并后的 Cookie、状态码
func httpPostForm(client *http.Client, target string, form url.Values, cookie, ua, referer string, extraHeaders map[string]string) (string, string, int, error) {
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	setCommonHeaders(req, cookie, ua, referer, extraHeaders)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", "", resp.StatusCode, err
	}
	merged := mergeCookies(cookie, resp)
	return string(data), merged, resp.StatusCode, nil
}

// httpPostJSON 提交 JSON POST,返回响应体文本、合并后的 Cookie、状态码 来自Trae
func httpPostJSON(client *http.Client, target string, body any, cookie, ua, referer string, extraHeaders map[string]string) (string, string, int, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return "", "", 0, err
	}
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(string(b)))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	setCommonHeaders(req, cookie, ua, referer, extraHeaders)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", "", resp.StatusCode, err
	}
	merged := mergeCookies(cookie, resp)
	return string(data), merged, resp.StatusCode, nil
}

// setCommonHeaders 设置通用请求头:UA/Cookie/Referer/Accept + 追加额外头 来自Trae
func setCommonHeaders(req *http.Request, cookie, ua, referer string, extra map[string]string) {
	if ua == "" {
		ua = model.DefaultUA
	}
	req.Header.Set("User-Agent", ua)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	for k, v := range extra {
		req.Header.Set(k, v)
	}
}

// mergeCookies 合并原 cookie 字符串与响应 Set-Cookie,新值覆盖同名旧值 来自Trae
// 用于 NexusPHP 签到:首页返回的新 cookie 需带入后续 POST 请求
func mergeCookies(old string, resp *http.Response) string {
	m := map[string]string{}
	// 先放原 cookie 来自Trae
	for _, pair := range strings.Split(old, ";") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		if idx := strings.Index(pair, "="); idx > 0 {
			m[strings.TrimSpace(pair[:idx])] = strings.TrimSpace(pair[idx+1:])
		}
	}
	// 再用响应 Set-Cookie 覆盖 来自Trae
	for _, c := range resp.Cookies() {
		if c.Name != "" {
			m[c.Name] = c.Value
		}
	}
	var parts []string
	for k, v := range m {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "; ")
}

// ---------- 结果判断辅助 ----------

// detectLoginFailed 检测响应是否含 Cookie 失效标志(NexusPHP 多数站 login.php) 来自Trae
func detectLoginFailed(html string) bool {
	return strings.Contains(html, "login.php")
}

// containsAny 任一关键字命中即返回 true(用于"成功"/"已签"等多关键词判断) 来自Trae
func containsAny(html string, keywords []string) bool {
	for _, k := range keywords {
		if k != "" && strings.Contains(html, k) {
			return true
		}
	}
	return false
}

// matchAnyRegex 任一正则命中即返回 true 来自Trae
func matchAnyRegex(html string, patterns []string) bool {
	for _, p := range patterns {
		if p == "" {
			continue
		}
		if re, err := regexp.Compile(p); err == nil && re.MatchString(html) {
			return true
		}
	}
	return false
}

// ---------- csrf/参数提取辅助 ----------

// extractMetaCSRF 从 HTML 提取 <meta name="{name}" content="..."> 的 content 值 来自Trae
// 用于 hdchina(x-csrf)/zhuque(x-csrf-token) 等站点的 csrf token 提取
// 用正则实现,不引入 xpath/golang.org/x/net 依赖
func extractMetaCSRF(html, name string) string {
	// 匹配 <meta name="x-csrf" content="xxx"> 与属性顺序互换的写法 来自Trae
	pattern := `<meta\s+[^>]*name\s*=\s*["']` + regexp.QuoteMeta(name) + `["'][^>]*content\s*=\s*["']([^"']+)["'][^>]*>`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	if m := re.FindStringSubmatch(html); len(m) >= 2 {
		return m[1]
	}
	// 兼容 content 在 name 之前的写法:<meta content="xxx" name="x-csrf"> 来自Trae
	pattern2 := `<meta\s+[^>]*content\s*=\s*["']([^"']+)["'][^>]*name\s*=\s*["']` + regexp.QuoteMeta(name) + `["'][^>]*>`
	re2, err := regexp.Compile(pattern2)
	if err == nil {
		if m := re2.FindStringSubmatch(html); len(m) >= 2 {
			return m[1]
		}
	}
	return ""
}

// extractFirstGroup 用正则提取第一个捕获组,提取失败返回空串 来自Trae
// 用于 ttg 从首页 JS 提取 signed_timestamp/signed_token
func extractFirstGroup(html, pattern string) string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	if m := re.FindStringSubmatch(html); len(m) >= 2 {
		return m[1]
	}
	return ""
}

// extractInputValue 提取 <input name="{name}" value="xxx"> 的 value 来自Trae
// 用于 u2/答题站从表单提取隐藏字段
func extractInputValue(html, name string) string {
	pattern := `<input\s+[^>]*name\s*=\s*["']` + regexp.QuoteMeta(name) + `["'][^>]*value\s*=\s*["']([^"']*)["'][^>]*>`
	re, err := regexp.Compile(pattern)
	if err == nil {
		if m := re.FindStringSubmatch(html); len(m) >= 2 {
			return m[1]
		}
	}
	pattern2 := `<input\s+[^>]*value\s*=\s*["']([^"']*)["'][^>]*name\s*=\s*["']` + regexp.QuoteMeta(name) + `["'][^>]*>`
	re2, err := regexp.Compile(pattern2)
	if err == nil {
		if m := re2.FindStringSubmatch(html); len(m) >= 2 {
			return m[1]
		}
	}
	return ""
}

// extractAllInputValues 提取所有同名 input 的 value(用于 choice[] 多选项) 来自Trae
func extractAllInputValues(html, name string) []string {
	pattern := `<input\s+[^>]*name\s*=\s*["']` + regexp.QuoteMeta(name) + `["'][^>]*value\s*=\s*["']([^"']*)["'][^>]*>`
	re, err := regexp.Compile(pattern)
	if err == nil {
		matches := re.FindAllStringSubmatch(html, -1)
		out := make([]string, 0, len(matches))
		for _, m := range matches {
			if len(m) >= 2 {
				out = append(out, m[1])
			}
		}
		return out
	}
	return nil
}

// extractAttr 从单个 HTML 标签字符串中提取指定属性的值(name/value/type 等) 来自Trae
// 仅处理形如 attr="value" 或 attr='value' 的属性,用于解析被独立切出的标签片段
func extractAttr(tag, attr string) string {
	pattern := `\b` + regexp.QuoteMeta(attr) + `\s*=\s*["']([^"']*)["']`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	if m := re.FindStringSubmatch(tag); len(m) >= 2 {
		return m[1]
	}
	return ""
}

// extractSubmitButtons 提取所有 <input type="submit" name="x" value="y"> 的 (name,value) 对,保持文档顺序 来自Trae
// 用于 u2 随机选择一个 submit 按钮提交签到
func extractSubmitButtons(html string) [][2]string {
	pattern := `<input\s+[^>]*type\s*=\s*["']submit["'][^>]*>`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	tags := re.FindAllString(html, -1)
	out := make([][2]string, 0, len(tags))
	for _, tag := range tags {
		name := extractAttr(tag, "name")
		val := extractAttr(tag, "value")
		if name != "" {
			out = append(out, [2]string{name, val})
		}
	}
	return out
}
