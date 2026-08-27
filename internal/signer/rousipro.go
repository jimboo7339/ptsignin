// 来自Trae: RousiPro(肉丝)签到器——纯 API 签到,无 cookie/无页面/无 csrf
// 参考 MoviePilot-Plugins/autosignin/sites/rousipro.py 实现
// 流程:POST /api/points/attendance JSON {"mode":"fixed"} -> 优先 api-token 头,401 回退 Authorization: Bearer
// 判断:200+code0 成功,400+code1 已签,401 失效
package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"ptsignin/internal/model"
)

// RousiProSigner 肉丝签到器,匹配 rousi.pro 来自Trae
type RousiProSigner struct {
	client *http.Client
}

// NewRousiPro 构造肉丝签到器 来自Trae
func NewRousiPro(client *http.Client) *RousiProSigner {
	return &RousiProSigner{client: client}
}

// Match 匹配 rousi.pro 主机名 来自Trae
func (r *RousiProSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "rousi.pro")
}

// Signin 执行肉丝 API 签到:优先 api-token,401 回退 Bearer token 来自Trae
func (r *RousiProSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	token := strings.TrimSpace(site.Token)
	if token == "" {
		return model.ResultError, "rousi.pro 未配置 Token(apikey 或 bearer token)", nil
	}
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://rousi.pro"
	}
	apiURL := base + "/api/points/attendance"
	body := map[string]any{"mode": "fixed"}

	// 1) 优先用 api-token 头提交 来自Trae
	result, msg := r.tryAttend(ctx, apiURL, body, token, "api-token", ua)
	if result != model.ResultError || msg == "" {
		// 成功/已签/失败(非认证)直接返回;只有认证失败才回退 来自Trae
		if !strings.Contains(msg, "认证失效") && !strings.Contains(msg, "401") {
			return result, msg, nil
		}
	}

	// 2) api-token 认证失败,回退 Authorization: Bearer 来自Trae
	result2, msg2 := r.tryAttend(ctx, apiURL, body, token, "Authorization", ua)
	return result2, msg2, nil
}

// tryAttend 用指定头提交签到,返回结果与描述 来自Trae
// headerMode: "api-token" 或 "Authorization"(后者自动加 Bearer 前缀)
func (r *RousiProSigner) tryAttend(ctx context.Context, apiURL string, body any, token, headerMode, ua string) (model.SigninResult, string) {
	headers := map[string]string{
		"Accept": "application/json, text/plain, */*",
	}
	if headerMode == "Authorization" {
		headers["Authorization"] = "Bearer " + token
	} else {
		headers["api-token"] = token
	}
	resp, _, status, err := httpPostJSON(r.client, apiURL, body, "", ua, "", headers)
	if err != nil {
		return model.ResultError, "rousi.pro 请求失败: " + err.Error()
	}
	var r2 struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal([]byte(resp), &r2)
	if status == 200 && r2.Code == 0 {
		return model.ResultSuccess, "签到成功"
	}
	if status == 400 && r2.Code == 1 {
		return model.ResultAlready, "今日已签到"
	}
	if status == 401 {
		return model.ResultError, "rousi.pro 认证失效或不支持签到"
	}
	return model.ResultFailed, fmt.Sprintf("签到失败(状态码%d code=%d %s)", status, r2.Code, r2.Msg)
}
