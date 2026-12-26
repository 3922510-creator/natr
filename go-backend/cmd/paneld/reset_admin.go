package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-backend/internal/security"
	"go-backend/internal/store/repo"
)

// resetAdmin is a local maintenance command, not an HTTP endpoint. Read secrets
// from stdin so they are not part of the process arguments or environment.
func resetAdmin(path string, input io.Reader) error {
	s := bufio.NewScanner(io.LimitReader(input, 4096))
	if !s.Scan() {
		return errors.New("请输入管理员账号和新密码")
	}
	name := strings.TrimSpace(s.Text())
	if !s.Scan() {
		return errors.New("缺少新密码")
	}
	password := s.Text()
	if s.Scan() || s.Err() != nil || strings.ContainsRune(name, 0) || (name != "" && !security.ValidUsername(name)) {
		return errors.New("账号或输入格式无效")
	}
	if err := security.ValidateNewPassword(password); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("找不到现有 SQLite 数据库")
	}
	r, err := repo.Open(path)
	if err != nil {
		return errors.New("无法打开面板数据库")
	}
	defer r.Close()
	u, err := r.GetUserByID(1)
	if err != nil || u == nil || u.RoleID != 0 || u.Status != 1 {
		return errors.New("找不到在用的初始管理员")
	}
	if name == "" {
		name = u.User
	}
	exists, err := r.UsernameExistsExceptID(name, u.ID)
	if err != nil || exists {
		return errors.New("账号已被使用或无法核对")
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return errors.New("密码处理失败")
	}
	if err := r.UpdateUserNameAndPassword(u.ID, name, hash, time.Now().UnixMilli(), u.PasswordChangedAt); err != nil {
		return errors.New("凭据未更新，请重试")
	}
	return nil
}
