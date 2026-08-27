// 来自Trae: 浏览器扩展批量导入 Cookie 相关接口(域名清单 + 回填)
package server

import (
	"net/http"
	"net/url"
	"strings"

	"ptsignin/internal/store"
)

// siteDomain 返回给扩展的最小站点信息，便于按域名读取 Cookie 来自Trae
type siteDomain struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Domain string `json:"domain"`
}

// importItem 单条导入项：site_id 优先，否则按 domain 匹配站点 来自Trae
type importItem struct {
	SiteID int64  `json:"site_id"`
	Domain string `json:"domain"`
	Cookie string `json:"cookie"`
}

// importReq 批量导入请求体 来自Trae
type importReq struct {
	Items []importItem `json:"items"`
}

// importResult 批量导入结果汇总 来自Trae
type importResult struct {
	Updated []string `json:"updated"`
	Skipped []string `json:"skipped"`
	Failed  []string `json:"failed"`
}

// hostOf 从站点 URL 中提取主机名(用于 chrome.cookies.getAll 的 domain 参数) 来自Trae
func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// 缺协议时补上 https:// 便于 url.Parse 解析出 Host 来自Trae
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Hostname() // 去掉端口，只保留主机名 来自Trae
}

// handleSitesDomains 返回全部站点的 id/名称/URL/域名，供扩展遍历取 Cookie 来自Trae
func (s *Server) handleSitesDomains(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListSites()
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	out := make([]siteDomain, 0, len(list))
	for _, st := range list {
		out = append(out, siteDomain{
			ID:     st.ID,
			Name:   st.Name,
			URL:    st.URL,
			Domain: hostOf(st.URL),
		})
	}
	writeJSON(w, 200, out)
}

// handleImportCookies 接收扩展回传的 Cookie 并回填到对应站点 来自Trae
func (s *Server) handleImportCookies(w http.ResponseWriter, r *http.Request) {
	var req importReq
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}

	// 一次性加载全部站点，建立 id 与 域名 两套索引(域名匹配支持后缀兜底) 来自Trae
	sites, err := store.ListSites()
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	byID := make(map[int64]string, len(sites))         // id -> 站点名称
	byHost := make(map[string]string, len(sites))      // host -> 站点名称
	host2id := make(map[string]int64, len(sites))      // host -> 站点ID
	for _, st := range sites {
		byID[st.ID] = st.Name
		h := hostOf(st.URL)
		if h != "" {
			byHost[h] = st.Name
			host2id[h] = st.ID
		}
	}

	res := importResult{
		Updated: []string{},
		Skipped: []string{},
		Failed:  []string{},
	}
	for _, it := range req.Items {
		// 1) 优先按 site_id 定位 来自Trae
		var id int64
		var name string
		if it.SiteID > 0 {
			if n, ok := byID[it.SiteID]; ok {
				id, name = it.SiteID, n
			}
		}
		// 2) 否则按 domain 兜底匹配(后缀包含即可，兼容带子域的情况) 来自Trae
		if id == 0 && it.Domain != "" {
			if hid, ok := host2id[it.Domain]; ok {
				id, name = hid, byHost[it.Domain]
			} else {
				for h, hid := range host2id {
					if strings.HasSuffix(it.Domain, h) || strings.HasSuffix(h, it.Domain) {
						id, name = hid, byHost[h]
						break
					}
				}
			}
		}
		if id == 0 {
			res.Failed = append(res.Failed, it.Domain)
			continue
		}
		// 3) 空字符串视为该站点未登录，记为跳过 来自Trae
		if strings.TrimSpace(it.Cookie) == "" {
			res.Skipped = append(res.Skipped, name)
			continue
		}
		if err := store.UpdateSiteCookie(id, it.Cookie); err != nil {
			res.Failed = append(res.Failed, name)
			continue
		}
		res.Updated = append(res.Updated, name)
	}
	writeJSON(w, 200, res)
}
