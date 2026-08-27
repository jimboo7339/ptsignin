// 来自Trae: 极简5位cron表达式解析与匹配，纯标准库实现
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Spec 解析后的 cron 调度计划，5个字段对应 分/时/日/月/周 来自Trae
type Spec struct {
	min, hour, dom, month, dow map[int]bool // 各字段允许值的集合 来自Trae
	domStar, dowStar            bool         // 日、周是否为通配*，用于两者同时受限时取或 来自Trae
}

// Parse 解析5位标准cron表达式(分 时 日 月 周) 来自Trae
func Parse(expr string) (*Spec, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, fmt.Errorf("需要5位cron字段，当前%d位", len(fields))
	}
	s := &Spec{}
	var err error
	if s.min, err = parseField(fields[0], 0, 59); err != nil {
		return nil, fmt.Errorf("分钟字段: %w", err)
	}
	if s.hour, err = parseField(fields[1], 0, 23); err != nil {
		return nil, fmt.Errorf("小时字段: %w", err)
	}
	if s.dom, s.domStar, err = parseFieldStar(fields[2], 1, 31); err != nil {
		return nil, fmt.Errorf("日字段: %w", err)
	}
	if s.month, err = parseField(fields[3], 1, 12); err != nil {
		return nil, fmt.Errorf("月字段: %w", err)
	}
	if s.dow, s.dowStar, err = parseFieldStar(fields[4], 0, 7); err != nil {
		return nil, fmt.Errorf("周字段: %w", err)
	}
	// 周字段7视为星期日，统一映射为0 来自Trae
	if s.dow[7] {
		delete(s.dow, 7)
		s.dow[0] = true
	}
	return s, nil
}

// parseField 解析单个字段为允许值集合 来自Trae
func parseField(field string, min, max int) (map[int]bool, error) {
	m, _, err := parseFieldStar(field, min, max)
	return m, err
}

// parseFieldStar 解析字段并返回是否为通配* 来自Trae
func parseFieldStar(field string, min, max int) (map[int]bool, bool, error) {
	set := map[int]bool{}
	star := true
	// 按逗号拆分列表项 来自Trae
	for _, part := range strings.Split(field, ",") {
		p := strings.TrimSpace(part)
		if p == "*" {
			for i := min; i <= max; i++ {
				set[i] = true
			}
			continue
		}
		star = false
		low, high, step := min, max, 1
		// 处理步长 a-b/n 或 */n 来自Trae
		var rangePart string
		if idx := strings.Index(p, "/"); idx >= 0 {
			rangePart = p[:idx]
			n, err := strconv.Atoi(p[idx+1:])
			if err != nil || n <= 0 {
				return nil, false, fmt.Errorf("步长无效: %s", p)
			}
			step = n
		} else {
			rangePart = p
		}
		// 处理区间 a-b 来自Trae
		if rangePart == "*" {
			low, high = min, max
		} else if dash := strings.Index(rangePart, "-"); dash >= 0 {
			a, err := strconv.Atoi(rangePart[:dash])
			if err != nil {
				return nil, false, fmt.Errorf("区间起始无效: %s", rangePart)
			}
			b, err := strconv.Atoi(rangePart[dash+1:])
			if err != nil {
				return nil, false, fmt.Errorf("区间结束无效: %s", rangePart)
			}
			if a > b {
				a, b = b, a
			}
			low, high = a, b
		} else {
			v, err := strconv.Atoi(rangePart)
			if err != nil {
				return nil, false, fmt.Errorf("数值无效: %s", rangePart)
			}
			low, high = v, v
			// 单值带步长时，区间扩展到max，如 9/2 => 9-max 步长2 来自Trae
			if idx := strings.Index(p, "/"); idx >= 0 {
				high = max
			}
		}
		// 越界校验，非法值直接报错而非静默截断 来自Trae
		if low < min || low > max {
			return nil, false, fmt.Errorf("值 %d 超出范围(%d-%d)", low, min, max)
		}
		if high < min || high > max {
			return nil, false, fmt.Errorf("值 %d 超出范围(%d-%d)", high, min, max)
		}
		for i := low; i <= high; i += step {
			set[i] = true
		}
	}
	return set, star, nil
}

// Match 判断给定时间(分钟粒度)是否匹配调度计划 来自Trae
func (s *Spec) Match(t time.Time) bool {
	mMin := s.min[t.Minute()]
	mHour := s.hour[t.Hour()]
	mMonth := s.month[int(t.Month())]
	mDom := s.dom[t.Day()]
	mDow := s.dow[int(t.Weekday())]
	// 日与周：两者同时受限时取或；至少一方为通配时取与(通配方恒命中) 来自Trae
	var dayOK bool
	if !s.domStar && !s.dowStar {
		dayOK = mDom || mDow
	} else {
		dayOK = mDom && mDow
	}
	return mMin && mHour && mMonth && dayOK
}

// Next 返回从 from 之后下一个匹配的分钟时间，无匹配(超过4年)返回零值 来自Trae
func (s *Spec) Next(from time.Time) time.Time {
	t := from.Truncate(time.Minute).Add(time.Minute)
	// 最多扫描4年，避免极端表达式无限循环 来自Trae
	limit := from.AddDate(4, 0, 0)
	for t.Before(limit) {
		if s.Match(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}
