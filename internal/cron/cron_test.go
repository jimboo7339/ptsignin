// 来自Trae: cron包的单元测试，验证表达式解析/匹配/下一跳逻辑
package cron

import (
	"testing"
	"time"
)

// mustParse 解析失败即终止测试 来自Trae
func mustParse(t *testing.T, expr string) *Spec {
	t.Helper()
	s, err := Parse(expr)
	if err != nil {
		t.Fatalf("Parse(%q) error: %v", expr, err)
	}
	return s
}

// mk 构造UTC时间 来自Trae
func mk(year, month, day, hour, min int) time.Time {
	return time.Date(year, time.Month(month), day, hour, min, 0, 0, time.UTC)
}

func TestParseInvalid(t *testing.T) {
	// 字段数量/内容非法应报错 来自Trae
	bad := []string{"", "0 9", "0 9 * * * *", "a b c d e", "0 25 * * *", "0 9 * * 8", "0 9 * * * /"}
	for _, e := range bad {
		if _, err := Parse(e); err == nil {
			t.Errorf("Parse(%q) 期望报错但成功", e)
		}
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		expr string
		t    time.Time
		want bool
	}{
		{"0 9 * * *", mk(2026, 8, 26, 9, 0), true},
		{"0 9 * * *", mk(2026, 8, 26, 9, 5), false},
		{"0 9 * * *", mk(2026, 8, 26, 10, 0), false},
		{"*/30 * * * *", mk(2026, 8, 26, 9, 0), true},
		{"*/30 * * * *", mk(2026, 8, 26, 9, 30), true},
		{"*/30 * * * *", mk(2026, 8, 26, 9, 15), false},
		{"0 9,21 * * *", mk(2026, 8, 26, 9, 0), true},
		{"0 9,21 * * *", mk(2026, 8, 26, 21, 0), true},
		{"0 9,21 * * *", mk(2026, 8, 26, 10, 0), false},
		{"30 8 * * *", mk(2026, 8, 26, 8, 30), true},
		{"30 8 * * *", mk(2026, 8, 26, 8, 31), false},
		{"0 0 1 * *", mk(2026, 9, 1, 0, 0), true},
		{"0 0 1 * *", mk(2026, 9, 2, 0, 0), false},
		// 周字段：2026-01-05为周一, 2026-01-06为周二 来自Trae
		{"0 0 * * 1", mk(2026, 1, 5, 0, 0), true},
		{"0 0 * * 1", mk(2026, 1, 6, 0, 0), false},
		// 7=周日，2026-01-04为周日 来自Trae
		{"0 0 * * 7", mk(2026, 1, 4, 0, 0), true},
	}
	for _, c := range cases {
		s := mustParse(t, c.expr)
		if got := s.Match(c.t); got != c.want {
			t.Errorf("Match(%s) at %s = %v, want %v", c.expr, c.t.Format("01-02 15:04"), got, c.want)
		}
	}
}

func TestMatchDomDowOr(t *testing.T) {
	// 日与周同时受限时取或：2026-01-05是周一(周一=1)但不是1号 来自Trae
	s := mustParse(t, "0 0 1 * 1")
	if !s.Match(mk(2026, 1, 5, 0, 0)) { // 周一命中
		t.Error("dom/dow 受限时应满足dow命中")
	}
	// 2026-01-01是周四(4)但不是周一，仅dom命中(1号) 来自Trae
	if !s.Match(mk(2026, 1, 1, 0, 0)) {
		t.Error("dom/dow 受限时应满足dom命中")
	}
	// 2026-01-06是周二(2)且非1号，不应命中 来自Trae
	if s.Match(mk(2026, 1, 6, 0, 0)) {
		t.Error("dom/dow 都不命中时应返回false")
	}
}

func TestNext(t *testing.T) {
	cases := []struct {
		expr string
		from time.Time
		want time.Time
	}{
		{"0 9 * * *", mk(2026, 8, 26, 8, 0), mk(2026, 8, 26, 9, 0)},
		{"0 9 * * *", mk(2026, 8, 26, 9, 0), mk(2026, 8, 27, 9, 0)},
		{"0 0 1 * *", mk(2026, 8, 26, 9, 0), mk(2026, 9, 1, 0, 0)},
		{"*/30 * * * *", mk(2026, 8, 26, 9, 10), mk(2026, 8, 26, 9, 30)},
		{"30 8 * * *", mk(2026, 8, 26, 8, 30), mk(2026, 8, 27, 8, 30)},
	}
	for _, c := range cases {
		s := mustParse(t, c.expr)
		got := s.Next(c.from)
		if !got.Equal(c.want) {
			t.Errorf("Next(%s) from %s = %s, want %s", c.expr, c.from.Format("01-02 15:04"), got.Format("2006-01-02 15:04"), c.want.Format("2006-01-02 15:04"))
		}
	}
}
