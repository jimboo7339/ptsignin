// 来自Trae: 存储层单元测试，验证站点/日志/设置的增删改查与持久化
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"ptsignin/internal/model"
)

// openTemp 打开临时存储并清理状态 来自Trae
func openTemp(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.json")
	if err := Open(path); err != nil {
		t.Fatalf("Open error: %v", err)
	}
	return path
}

func TestSiteCRUD(t *testing.T) {
	openTemp(t)
	// 新增 来自Trae
	site := &model.Site{Name: "t1", URL: "https://a.com", Enabled: true, SigninMethod: "GET", Timeout: 10}
	id, err := CreateSite(site)
	if err != nil || id != 1 {
		t.Fatalf("CreateSite id=%d err=%v", id, err)
	}
	// 查询 来自Trae
	got, err := GetSite(1)
	if err != nil || got.Name != "t1" {
		t.Fatalf("GetSite err=%v got=%+v", err, got)
	}
	// 列表 来自Trae
	list, _ := ListSites()
	if len(list) != 1 {
		t.Fatalf("ListSites len=%d", len(list))
	}
	// 更新 来自Trae
	got.Name = "t2"
	got.Enabled = false
	if err := UpdateSite(got); err != nil {
		t.Fatalf("UpdateSite err=%v", err)
	}
	got2, _ := GetSite(1)
	if got2.Name != "t2" || got2.Enabled != false {
		t.Fatalf("UpdateSite 未生效: %+v", got2)
	}
	// 已启用列表应为空(刚禁用) 来自Trae
	en, _ := ListEnabledSites()
	if len(en) != 0 {
		t.Fatalf("ListEnabledSites len=%d", len(en))
	}
	// 删除 来自Trae
	if err := DeleteSite(1); err != nil {
		t.Fatalf("DeleteSite err=%v", err)
	}
	if _, err := GetSite(1); err == nil {
		t.Fatal("删除后仍能查到")
	}
}

func TestLogs(t *testing.T) {
	openTemp(t)
	// 写入多条日志 来自Trae
	for i := 0; i < 5; i++ {
		_ = AddLog(&model.SigninLog{SiteID: 1, SiteName: "s", Result: model.ResultSuccess, Success: true, Message: "ok", Source: "manual"})
	}
	items, total, _ := ListLogs(1, 2)
	if total != 5 || len(items) != 2 {
		t.Fatalf("ListLogs total=%d len=%d", total, len(items))
	}
	// 倒序：最早写入应排最后(此处只校验总数与条数) 来自Trae
	all, _, _ := ListLogs(1, 100)
	if len(all) != 5 {
		t.Fatalf("ListLogs all len=%d", len(all))
	}
	// 清空 来自Trae
	_ = ClearLogs()
	_, total2, _ := ListLogs(1, 10)
	if total2 != 0 {
		t.Fatalf("ClearLogs 后 total=%d", total2)
	}
}

func TestSettings(t *testing.T) {
	openTemp(t)
	s, _ := GetSettings()
	if s.Cron != "0 9 * * *" {
		t.Fatalf("默认cron错误: %s", s.Cron)
	}
	// 保存并重新加载(用新实例打开同一文件验证持久化) 来自Trae
	path := Default.path
	s.Cron = "*/5 * * * *"
	s.Concurrency = 8
	_ = SaveSettings(s)
	if err := Open(path); err != nil { // 重新加载 来自Trae
		t.Fatalf("重新Open err=%v", err)
	}
	s2, _ := GetSettings()
	if s2.Cron != "*/5 * * * *" || s2.Concurrency != 8 {
		t.Fatalf("设置未持久化: %+v", s2)
	}
}

// TestLogsJSONLPersistence 验证日志走 JSONL 追加写,重启后能从文件恢复 来自Trae
// 这是方案 B 的核心:写日志零重写,重启按需加载
func TestLogsJSONLPersistence(t *testing.T) {
	path := openTemp(t)
	// 写 5 条日志,每条 ID 自增 来自Trae
	for i := 0; i < 5; i++ {
		if err := AddLog(&model.SigninLog{SiteID: 1, SiteName: "s", Result: model.ResultSuccess, Success: true, Message: "ok", Source: "manual"}); err != nil {
			t.Fatalf("AddLog[%d] err=%v", i, err)
		}
	}
	// 检查 jsonl 文件确实存在且非空 来自Trae
	logPath := Default.logPath
	if b, err := os.ReadFile(logPath); err != nil || len(b) == 0 {
		t.Fatalf("日志 jsonl 文件未生成或为空: err=%v len=%d", err, len(b))
	}
	// 检查主 json 不再含 logs 字段(迁移后应剥离) 来自Trae
	mb, _ := os.ReadFile(path)
	var probe struct {
		Logs []model.SigninLog `json:"logs"`
	}
	_ = json.Unmarshal(mb, &probe)
	if len(probe.Logs) != 0 {
		t.Fatalf("主 json 仍含 logs 字段(len=%d),应已迁移到 jsonl", len(probe.Logs))
	}
	// 重新 Open:从 jsonl 恢复日志到内存 来自Trae
	if err := Open(path); err != nil {
		t.Fatalf("重新Open err=%v", err)
	}
	all, total, _ := ListLogs(1, 100)
	if total != 5 || len(all) != 5 {
		t.Fatalf("重启后日志未恢复: total=%d len=%d", total, len(all))
	}
	// ID 应连续且自增(1..5) 来自Trae
	for i, l := range all {
		expectID := int64(5 - i) // ListLogs 倒序,第0条应是最新(id=5) 来自Trae
		if l.ID != expectID {
			t.Fatalf("日志ID顺序错误: idx=%d got id=%d want=%d", i, l.ID, expectID)
		}
	}
	// 新增一条后 ID 应从 6 继续(不冲突) 来自Trae
	_ = AddLog(&model.SigninLog{SiteID: 1, SiteName: "s", Result: model.ResultSuccess, Success: true, Message: "new", Source: "manual"})
	latest, _, _ := ListLogs(1, 1)
	if len(latest) != 1 || latest[0].ID != 6 {
		t.Fatalf("重启后 nextLogID 未正确推导: got=%+v", latest)
	}
}

// TestLogsLegacyMigration 验证旧版主 json(含 logs/next_log_id)能迁移到 jsonl 来自Trae
// 模拟升级场景:用户旧数据 logs 在主 json 里,新版本 Open 应一次性迁移
func TestLogsLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ptsignin.json")
	logPath := logsPathOf(path)
	// 构造旧版主 json:logs 与 next_log_id 直接写在主文件里 来自Trae
	legacy := map[string]any{
		"sites":        []model.Site{},
		"next_site_id": int64(1),
		"next_log_id":  int64(3),
		"logs": []model.SigninLog{
			{ID: 1, SiteName: "A", Result: model.ResultSuccess, Message: "ok1", Source: "cron"},
			{ID: 2, SiteName: "B", Result: model.ResultFailed, Message: "fail", Source: "cron"},
		},
	}
	b, _ := json.MarshalIndent(legacy, "", "  ")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatalf("写旧版主 json 失败: %v", err)
	}
	// 此时 jsonl 不存在,Open 应触发迁移 来自Trae
	if err := Open(path); err != nil {
		t.Fatalf("Open(旧版) err=%v", err)
	}
	// jsonl 应已生成并含 2 条迁移日志 来自Trae
	lb, err := os.ReadFile(logPath)
	if err != nil || len(lb) == 0 {
		t.Fatalf("迁移后 jsonl 未生成或为空: err=%v", err)
	}
	all, total, _ := ListLogs(1, 100)
	if total != 2 || len(all) != 2 {
		t.Fatalf("迁移后日志数量不对: total=%d len=%d", total, len(all))
	}
	// nextLogID 应从旧日志推导:迁移了 id=1,2 两条,下一条应为 3 来自Trae
	// (旧文件 next_log_id=3 含义就是"下一条用 3",与从 logs 推导一致)
	_ = AddLog(&model.SigninLog{SiteName: "C", Result: model.ResultSuccess, Message: "new", Source: "manual"})
	latest, _, _ := ListLogs(1, 1)
	if len(latest) != 1 || latest[0].ID != 3 {
		t.Fatalf("迁移后 nextLogID 推导错误: got=%+v", latest)
	}
	// 主 json 应已剥离 logs 字段(重新读文件验证) 来自Trae
	mb2, _ := os.ReadFile(path)
	var probe struct {
		Logs      []model.SigninLog `json:"logs"`
		NextLogID int64             `json:"next_log_id"`
	}
	_ = json.Unmarshal(mb2, &probe)
	if len(probe.Logs) != 0 {
		t.Fatalf("迁移后主 json 仍含 logs(len=%d)", len(probe.Logs))
	}
}

// TestLogsCompact 验证超 compactThreshold 时触发 compact 重写 jsonl,文件与内存一致 来自Trae
// 写到 compactThreshold+1 条:第 (compactThreshold+1) 条 append 后内存 > compactThreshold,
// 触发 compact 裁剪到 maxLogs 并重写文件;之后不再 append,内存精确等于 maxLogs
func TestLogsCompact(t *testing.T) {
	openTemp(t)
	n := compactThreshold + 1
	for i := 0; i < n; i++ {
		if err := AddLog(&model.SigninLog{SiteName: "s", Result: model.ResultSuccess, Success: true, Message: "ok", Source: "manual"}); err != nil {
			t.Fatalf("AddLog[%d] err=%v", i, err)
		}
	}
	_, total, _ := ListLogs(1, maxLogs*2)
	if total != maxLogs {
		t.Fatalf("compact 后内存应精确等于 maxLogs=%d, 实际 total=%d", maxLogs, total)
	}
	// 重启后从 jsonl 加载,文件已被 compact 重写为 maxLogs 条,加载量应等于 maxLogs 来自Trae
	path := Default.path
	if err := Open(path); err != nil {
		t.Fatalf("重启 Open err=%v", err)
	}
	_, total2, _ := ListLogs(1, maxLogs*2)
	if total2 != maxLogs {
		t.Fatalf("重启后日志条数应为 maxLogs=%d, 实际 %d", maxLogs, total2)
	}
}
