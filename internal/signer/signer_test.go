// 来自Trae: 签到器纯函数测试，验证签到地址解析与请求头构造(不依赖套接字)
package signer

import (
	"strings"
	"testing"

	"ptsignin/internal/model"
)

func TestExtractMatchText(t *testing.T) {
	// 测试默认成功正则能捕获"获得魔力"等文字 来自Trae
	cases := []struct {
		html  string
		want  string
		found bool
	}{
		{`签到成功，获得100魔力`, "获得100魔力", true},
		{`签到成功，本次签到获得 1000 个魔力值`, "本次签到获得 1000 个魔力值", true},
		{`已连续签到 35 天`, "已连续签到 35 天", true},
		{`获得 500 金元宝`, "获得 500 金元宝", true},
		{`获得50水晶`, "获得50水晶", true},
		{`签到获得200积分`, "获得200积分", true}, // 获得\d+模式优先匹配 来自Trae
		{`今日已签到`, "", false}, // 已签到不在成功正则中
	}
	// 测试已签到正则(含PTTime) 来自Trae
	alreadyCases := []struct {
		html string
		want bool
	}{
		{`拒绝访问：已签到，无需再签`, true}, // PTTime 已签到文案 来自Trae
		{`今日已签到`, true},
		{`您已经签到了`, true},
	}
	for _, c := range cases {
		got := extractMatchText(c.html, defaultSuccessPatterns)
		if c.found {
			if got != c.want {
				t.Errorf("extractMatchText(%q)=%q want %q", c.html, got, c.want)
			}
		} else {
			if got != "" {
				t.Errorf("extractMatchText(%q) 期望空,得到 %q", c.html, got)
			}
		}
	}
	// 测试已签到正则(含PTTime) 来自Trae
	for _, c := range alreadyCases {
		got := extractMatchText(c.html, defaultAlreadyPatterns)
		if c.want && got == "" {
			t.Errorf("已签到正则未命中: %q", c.html)
		}
		if !c.want && got != "" {
			t.Errorf("已签到正则误命中: %q 得到 %q", c.html, got)
		}
	}
}

func TestResolveURL(t *testing.T) {
	cases := []struct {
		base, signin string
		want         string
		wantErr      bool
	}{
		{"https://hdsky.me", "attendance.php", "https://hdsky.me/attendance.php", false},
		{"https://hdsky.me", "https://hdsky.me/signin.php", "https://hdsky.me/signin.php", false},
		{"https://hdsky.me", "", "https://hdsky.me/attendance.php", false}, // 未配置签到地址默认用/attendance.php 来自Trae
		{"https://a.com/", "/api/sign", "https://a.com/api/sign", false},
		{"", "https://x.com/s", "https://x.com/s", false},
		{"", "rel.php", "", true}, // 相对地址但无基础URL应报错 来自Trae
	}
	for _, c := range cases {
		got, err := resolveURL(c.base, c.signin)
		if c.wantErr {
			if err == nil {
				t.Errorf("resolveURL(%q,%q) 期望报错", c.base, c.signin)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveURL(%q,%q) err=%v", c.base, c.signin, err)
			continue
		}
		if got != c.want {
			t.Errorf("resolveURL(%q,%q)=%q want %q", c.base, c.signin, got, c.want)
		}
	}
}

func TestBuildHeaders(t *testing.T) {
	site := model.Site{
		URL:    "https://hdsky.me",
		Cookie: "ckey=cval",
		UA:     "TestUA/1.0",
		Token:  "Bearer abc",
		Headers: `{"X-Test":"1"}`,
	}
	h := buildHeaders(site)
	if h.Get("User-Agent") != "TestUA/1.0" {
		t.Errorf("UA设置错误: %s", h.Get("User-Agent"))
	}
	if h.Get("Cookie") != "ckey=cval" {
		t.Errorf("Cookie设置错误: %s", h.Get("Cookie"))
	}
	if h.Get("Authorization") != "Bearer abc" {
		t.Errorf("Token设置错误: %s", h.Get("Authorization"))
	}
	if h.Get("Referer") != "https://hdsky.me" {
		t.Errorf("Referer设置错误: %s", h.Get("Referer"))
	}
	if h.Get("X-Test") != "1" {
		t.Errorf("自定义头未生效")
	}
	// 未配置UA时使用默认UA 来自Trae
	h2 := buildHeaders(model.Site{Cookie: "a=b"})
	if !strings.HasPrefix(h2.Get("User-Agent"), "Mozilla/5.0") {
		t.Errorf("默认UA错误: %s", h2.Get("User-Agent"))
	}
}
