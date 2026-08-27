// 来自Trae: 导入(MP upsert) 单元测试，重点验证更新时保留签到专用字段、新建时字段留空
package store

import (
	"testing"

	"ptsignin/internal/model"
)

// TestUpsertSiteByHostPreservesSigninConfig 验证按域名 upsert 时保留用户已配置的签到地址/正则等字段 来自Trae
func TestUpsertSiteByHostPreservesSigninConfig(t *testing.T) {
	openTemp(t)
	// 预置一个已配置好签到专用字段的站点 来自Trae
	old := &model.Site{
		Name: "HDSky", URL: "https://hdsky.me", Cookie: "old-cookie",
		SigninURL: "attendance.php", SigninMethod: "POST", SigninBody: "x=1",
		SuccessRegex: "签到成功", AlreadyRegex: "已签到", Enabled: true, Timeout: 20,
	}
	if _, err := CreateSite(old); err != nil {
		t.Fatalf("CreateSite: %v", err)
	}

	// 用 MP 导入覆盖 cookie/ua/token/启用/超时，签到专用字段应保持不变 来自Trae
	id, created, err := UpsertSiteByHost("hdsky.me", "HDSky", "https://hdsky.me", "new-cookie", "UA", "T", 30, false)
	if err != nil {
		t.Fatalf("UpsertSiteByHost: %v", err)
	}
	if created {
		t.Fatalf("应更新已有站点，却新建了")
	}
	if id != 1 {
		t.Fatalf("返回 id=%d，期望 1", id)
	}
	got, _ := GetSite(1)
	// 可导入字段应被刷新 来自Trae
	if got.Cookie != "new-cookie" || got.UA != "UA" || got.Token != "T" || got.Timeout != 30 || got.Enabled != false {
		t.Fatalf("导入字段未更新: %+v", got)
	}
	// 签到专用字段必须保留 来自Trae
	if got.SigninURL != "attendance.php" || got.SigninMethod != "POST" || got.SigninBody != "x=1" ||
		got.SuccessRegex != "签到成功" || got.AlreadyRegex != "已签到" {
		t.Fatalf("签到专用字段被覆盖: %+v", got)
	}
}

// TestUpsertSiteByHostCreatesNew 验证域名未命中时新建站点且签到专用字段为空 来自Trae
func TestUpsertSiteByHostCreatesNew(t *testing.T) {
	openTemp(t)
	id, created, err := UpsertSiteByHost("m-team.org", "馒头", "https://mirror.m-team.org/", "c", "ua", "tok", 15, true)
	if err != nil {
		t.Fatalf("UpsertSiteByHost: %v", err)
	}
	if !created {
		t.Fatalf("应新建站点")
	}
	got, _ := GetSite(id)
	if got.Name != "馒头" || got.Cookie != "c" || got.Token != "tok" || got.Enabled != true {
		t.Fatalf("新建字段不正确: %+v", got)
	}
	// 新建站点签到专用字段应为空，默认方法 GET 来自Trae
	if got.SigninURL != "" || got.SuccessRegex != "" || got.SigninMethod != "GET" {
		t.Fatalf("新建站点签到字段应留空: %+v", got)
	}
}
