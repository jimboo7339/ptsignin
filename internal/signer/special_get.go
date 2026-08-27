// 来自Trae: 特殊 GET 流程签到器集合——btschool/hdupt/haidan/yemapt
// 这几站都是纯 GET 签到但判断逻辑各自不同,不适合并入 NexusPHP 通用配置表,各独立实现
// 参考 MoviePilot-Plugins/autosignin/sites/{btschool,hdupt,haidan,yema}.py
package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"ptsignin/internal/model"
)

// ---------- BTSchool(bootstrap) ----------

// BTSchoolSigner 北视签到器,匹配 pt.btschool.club 来自Trae
// 流程:GET首页 -> 含"每日签到"未签则 GET /index.php?action=addbonus -> "每日签到"消失即成功
type BTSchoolSigner struct {
	client *http.Client
}

// NewBTSchool 构造 btschool 签到器 来自Trae
func NewBTSchool(client *http.Client) *BTSchoolSigner {
	return &BTSchoolSigner{client: client}
}

// Match 匹配 pt.btschool.club 主机名 来自Trae
func (b *BTSchoolSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "btschool.club")
}

// Signin 执行 btschool 签到 来自Trae
func (b *BTSchoolSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://pt.btschool.club"
	}
	// 1) GET 首页,检测 cookie 失效与已签状态 来自Trae
	html, _, _, err := httpGet(b.client, base, site.Cookie, ua, base+"/", nil)
	if err != nil {
		return model.ResultError, "btschool 访问首页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	// 首页不含"每日签到"即视为今日已签(对齐插件:已签后首页无该字样) 来自Trae
	if !strings.Contains(html, "每日签到") {
		return model.ResultAlready, "今日已签到", nil
	}
	// 2) GET 签到接口,再次判断"每日签到"是否消失 来自Trae
	signURL := base + "/index.php?action=addbonus"
	html2, _, _, err := httpGet(b.client, signURL, site.Cookie, ua, base+"/", nil)
	if err != nil {
		return model.ResultError, "btschool 签到请求失败: " + err.Error(), err
	}
	if !strings.Contains(html2, "每日签到") {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, "签到失败", nil
}

// ---------- HDUpt(hdu) ----------

// HDUptSigner hdu 签到器,匹配 pt.hdupt.com 来自Trae
// 流程:GET首页(检测 <span id="yiqiandao"> 已签) -> GET /added.php?action=qiandao -> 返回含数字即成功
type HDUptSigner struct {
	client *http.Client
}

// NewHDUpt 构造 hdupt 签到器 来自Trae
func NewHDUpt(client *http.Client) *HDUptSigner {
	return &HDUptSigner{client: client}
}

// Match 匹配 hdupt.com 主机名 来自Trae
func (h *HDUptSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "hdupt.com")
}

// Signin 执行 hdupt 签到 来自Trae
func (h *HDUptSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://pt.hdupt.com"
	}
	// 1) GET 首页:检测 cookie 失效 + 已签(<span id="yiqiandao">) 来自Trae
	html, _, _, err := httpGet(h.client, base, site.Cookie, ua, base+"/", nil)
	if err != nil {
		return model.ResultError, "hdupt 访问首页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	if strings.Contains(html, `<span id="yiqiandao">`) {
		return model.ResultAlready, "今日已签到", nil
	}
	// 2) GET 签到接口 added.php?action=qiandao,返回含数字即成功 来自Trae
	signURL := base + "/added.php?action=qiandao"
	body, _, _, err := httpGet(h.client, signURL, site.Cookie, ua, base+"/", nil)
	if err != nil {
		return model.ResultError, "hdupt 签到请求失败: " + err.Error(), err
	}
	// 插件:返回文本含数字即签到成功(.23 等) 来自Trae
	if re := regexp.MustCompile(`\d`); re.MatchString(body) {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, fmt.Sprintf("签到失败(%s)", strings.TrimSpace(body)), nil
}

// ---------- HaiDan(海胆) ----------

// HaiDanSigner 海胆签到器,匹配 haidan.video 来自Trae
// 流程:GET /signin.php(触发签到,会302重定向到index.php) -> 重新带cookie GET /index.php -> 正则 已经打卡 判断
// 插件注释:signin.php 重定向请求不带 cookie,故需单独再 GET index.php 取真实结果
type HaiDanSigner struct {
	client *http.Client
}

// NewHaiDan 构造海胆签到器 来自Trae
func NewHaiDan(client *http.Client) *HaiDanSigner {
	return &HaiDanSigner{client: client}
}

// Match 匹配 haidan.video 主机名 来自Trae
func (h *HaiDanSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "haidan.video")
}

// Signin 执行海胆签到 来自Trae
func (h *HaiDanSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://www.haidan.video"
	}
	// 1) GET /signin.php 触发签到(跟随 302,结果不可靠,丢弃) 来自Trae
	_, _, _, err := httpGet(h.client, base+"/signin.php", site.Cookie, ua, base+"/", nil)
	if err != nil {
		return model.ResultError, "海胆签到请求失败: " + err.Error(), err
	}
	// 2) 重新带 cookie GET /index.php 取真实结果 来自Trae
	html, _, _, err := httpGet(h.client, base+"/index.php", site.Cookie, ua, base+"/", nil)
	if err != nil {
		return model.ResultError, "海胆访问结果页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	// 插件正则:(?<=value=")已经打卡(?="),Go 不支持后顾,改用 value="已经打卡" 包含判断 来自Trae
	if strings.Contains(html, `已经打卡`) {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, "签到失败", nil
}

// ---------- YemaPT(椰子PT) ----------

// YemaPTSigner 椰子PT签到器,匹配 yemapt.org 来自Trae
// 流程:GET {base}/api/consumer/checkIn(JSON 接口) -> success=true 即成功,失败取 errorMessage
// 参考插件 sites/yema.py:Content-Type: application/json + Accept: application/json
type YemaPTSigner struct {
	client *http.Client
}

// NewYemaPT 构造椰子PT签到器,复用引擎 HTTP 客户端 来自Trae
func NewYemaPT(client *http.Client) *YemaPTSigner {
	return &YemaPTSigner{client: client}
}

// Match 匹配 yemapt.org 主机名(对齐插件 site_url="yemapt.org" 的子串匹配) 来自Trae
func (y *YemaPTSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "yemapt.org")
}

// Signin 执行 yemapt 签到:GET /api/consumer/checkIn,按 JSON success 字段判断结果 来自Trae
func (y *YemaPTSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://yemapt.org"
	}
	// 插件用 urljoin(site.url, "api/consumer/checkIn");此处拼接为 {base}/api/consumer/checkIn 来自Trae
	target := base + "/api/consumer/checkIn"
	// 请求头对齐插件:Content-Type/Accept,Referer 用站点URL 来自Trae
	body, _, _, err := httpGet(y.client, target, site.Cookie, ua, site.URL, map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json, text/plain, */*",
	})
	if err != nil {
		return model.ResultError, "yemapt 签到请求失败: " + err.Error(), err
	}
	if body == "" {
		return model.ResultFailed, "签到失败，无法打开网站", nil
	}
	// JSON 判断:success=true 成功,否则取 errorMessage 作为失败原因 来自Trae
	var r struct {
		Success      bool   `json:"success"`
		ErrorMessage string `json:"errorMessage"`
	}
	if jerr := json.Unmarshal([]byte(body), &r); jerr != nil {
		return model.ResultFailed, fmt.Sprintf("yemapt 响应解析失败: %s", strings.TrimSpace(body)), nil
	}
	if r.Success {
		return model.ResultSuccess, "签到成功", nil
	}
	msg := strings.TrimSpace(r.ErrorMessage)
	if msg == "" {
		msg = "未知原因"
	}
	return model.ResultFailed, "签到失败，签到结果：" + msg, nil
}
