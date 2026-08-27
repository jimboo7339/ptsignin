// 来自Trae: ZHUQUE(朱雀)签到器——GET首页提取 csrf + POST 释放原神技能接口
// 参考 MoviePilot-Plugins/autosignin/sites/zhuque.py 实现
// 流程:GET 首页(检测cookie失效 + 提取 x-csrf-token) -> POST /api/gaming/fireGenshinCharacterMagic JSON {"all":1,"resetModal":"true"} header x-csrf-token -> JSON status==200 成功
// 朱雀本质为模拟登录刷魔力,无"已签"概念,每日释放技能
package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"ptsignin/internal/model"
)

// ZhuqueSigner 朱雀签到器,匹配 zhuque.in 来自Trae
type ZhuqueSigner struct {
	client *http.Client
}

// NewZhuque 构造朱雀签到器 来自Trae
func NewZhuque(client *http.Client) *ZhuqueSigner {
	return &ZhuqueSigner{client: client}
}

// Match 匹配 zhuque.in 主机名 来自Trae
func (z *ZhuqueSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "zhuque.in")
}

// Signin 执行朱雀签到(释放原神角色技能) 来自Trae
func (z *ZhuqueSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://zhuque.in"
	}
	referer := base + "/"

	// 1) GET 首页:检测 cookie 失效 + 提取 x-csrf-token 来自Trae
	html, _, _, err := httpGet(z.client, base, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "朱雀访问首页失败: " + err.Error(), err
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	csrf := extractMetaCSRF(html, "x-csrf-token")
	if csrf == "" {
		return model.ResultFailed, "签到失败：获取 x-csrf-token 失败", nil
	}

	// 2) POST 释放技能接口,JSON body + x-csrf-token 请求头 来自Trae
	apiURL := base + "/api/gaming/fireGenshinCharacterMagic"
	body := map[string]any{"all": 1, "resetModal": "true"}
	resp, _, _, err := httpPostJSON(z.client, apiURL, body, site.Cookie, ua, referer, map[string]string{
		"x-csrf-token": csrf,
	})
	if err != nil {
		return model.ResultError, "朱雀签到请求失败: " + err.Error(), err
	}
	var r struct {
		Status int `json:"status"`
		Data   struct {
			Code  string `json:"code"`
			Bonus int    `json:"bonus"`
		} `json:"data"`
	}
	if jerr := json.Unmarshal([]byte(resp), &r); jerr != nil {
		return model.ResultFailed, "朱雀签到响应解析失败: " + jerr.Error(), nil
	}
	if r.Status == 200 {
		return model.ResultSuccess, fmt.Sprintf("签到成功，获得魔力 %d", r.Data.Bonus), nil
	}
	return model.ResultFailed, fmt.Sprintf("签到失败(status=%d)", r.Status), nil
}
