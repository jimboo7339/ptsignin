// 来自Trae: 设置的读写实现(基于内存+JSON文件)
package store

import (
	"ptsignin/internal/model"
)

// GetSettings 读取全局设置 来自Trae
func GetSettings() (model.Settings, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Settings, nil
}

// SaveSettings 保存全局设置并持久化 来自Trae
func SaveSettings(settings model.Settings) error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Settings = settings
	return s.persist()
}
