// 来自Trae: 鉴权数据(密码哈希)读写实现
package store

import "ptsignin/internal/model"

// GetAuth 读取鉴权数据(密码哈希与盐) 来自Trae
func GetAuth() (model.Auth, error) {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Auth, nil
}

// SaveAuth 保存鉴权数据并持久化 来自Trae
func SaveAuth(a model.Auth) error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Auth = a
	return s.persist()
}
