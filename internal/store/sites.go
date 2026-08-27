// 来自Trae: 站点数据的增删改查实现(基于内存+JSON文件)
package store

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"ptsignin/internal/model"
)

// ListSites 查询全部站点，按 id 升序 来自Trae
func ListSites() ([]model.Site, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Site, len(s.d.Sites))
	copy(out, s.d.Sites)
	return out, nil
}

// GetSite 按 id 查询单个站点 来自Trae
func GetSite(id int64) (*model.Site, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Sites {
		if s.d.Sites[i].ID == id {
			site := s.d.Sites[i]
			return &site, nil
		}
	}
	return nil, fmt.Errorf("站点不存在: id=%d", id)
}

// CreateSite 新增站点，返回新 id 来自Trae
func CreateSite(site *model.Site) (int64, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	if site.SigninMethod == "" {
		site.SigninMethod = "GET"
	}
	site.ID = s.d.NextSiteID
	s.d.NextSiteID++
	now := time.Now()
	site.CreatedAt = now
	site.UpdatedAt = now
	s.d.Sites = append(s.d.Sites, *site)
	return site.ID, s.persist()
}

// UpdateSite 更新站点，全字段更新 来自Trae
func UpdateSite(site *model.Site) error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	if site.SigninMethod == "" {
		site.SigninMethod = "GET"
	}
	for i := range s.d.Sites {
		if s.d.Sites[i].ID == site.ID {
			site.CreatedAt = s.d.Sites[i].CreatedAt
			site.UpdatedAt = time.Now()
			s.d.Sites[i] = *site
			return s.persist()
		}
	}
	return fmt.Errorf("站点不存在: id=%d", site.ID)
}

// DeleteSite 按 id 删除站点 来自Trae
func DeleteSite(id int64) error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Sites {
		if s.d.Sites[i].ID == id {
			s.d.Sites = append(s.d.Sites[:i], s.d.Sites[i+1:]...)
			return s.persist()
		}
	}
	return fmt.Errorf("站点不存在: id=%d", id)
}

// UpsertSiteByHost 按主机名 upsert 站点：命中则只更新 MP 提供的字段(保留签到地址/正则等配置)，未命中则新建 来自Trae
// 用于从 MoviePilot site 表导入：MP 不含签到专用字段，更新时必须保留用户已填的 SigninURL/Method/Body/Headers/正则 来自Trae
func UpsertSiteByHost(host, name, siteURL, cookie, ua, token string, timeout int, enabled bool) (int64, bool, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	// 1) 已存在同名主机则更新可导入字段，保留签到专用配置 来自Trae
	for i := range s.d.Sites {
		if hostOf(s.d.Sites[i].URL) == host && host != "" {
			if name != "" {
				s.d.Sites[i].Name = name
			}
			if siteURL != "" {
				s.d.Sites[i].URL = siteURL
			}
			s.d.Sites[i].Cookie = cookie
			s.d.Sites[i].UA = ua
			s.d.Sites[i].Token = token
			if timeout > 0 {
				s.d.Sites[i].Timeout = timeout
			}
			s.d.Sites[i].Enabled = enabled
			s.d.Sites[i].UpdatedAt = time.Now()
			return s.d.Sites[i].ID, false, s.persist()
		}
	}
	// 2) 未命中则新建站点，签到专用字段留空，由用户后续在页面补全 来自Trae
	now := time.Now()
	site := model.Site{
		ID:        s.d.NextSiteID,
		Name:      name,
		URL:       siteURL,
		Cookie:    cookie,
		UA:        ua,
		Token:     token,
		Timeout:   timeout,
		Enabled:   enabled,
		SigninMethod: "GET",
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.d.NextSiteID++
	s.d.Sites = append(s.d.Sites, site)
	return site.ID, true, s.persist()
}

// hostOf 从站点 URL 提取主机名(供按域名匹配)，与 server 包同名函数实现一致 来自Trae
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

// UpdateSiteCookie 仅更新指定站点的 Cookie 字段(供浏览器扩展批量回填使用) 来自Trae
func UpdateSiteCookie(id int64, cookie string) error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Sites {
		if s.d.Sites[i].ID == id {
			s.d.Sites[i].Cookie = cookie
			s.d.Sites[i].UpdatedAt = time.Now()
			return s.persist()
		}
	}
	return fmt.Errorf("站点不存在: id=%d", id)
}

// ListEnabledSites 查询已启用的站点列表，供定时任务执行 来自Trae
func ListEnabledSites() ([]model.Site, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.Site
	for _, site := range s.d.Sites {
		if site.Enabled {
			out = append(out, site)
		}
	}
	return out, nil
}
