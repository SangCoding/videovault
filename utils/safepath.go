package utils

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ErrPathEscape 表示路径越界或包含不被允许的符号链接
var ErrPathEscape = errors.New("path escapes library root")

// CleanRel 校验并规范化「库内相对路径」，统一使用正斜杠。
// 空字符串表示库根。
func CleanRel(rel string) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", ErrPathEscape
	}
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "/" || rel == "." {
		return "", nil
	}
	// 绝对路径一律拒绝，绝不做「去掉开头斜杠」的隐式转换
	if filepath.IsAbs(rel) {
		return "", ErrPathEscape
	}
	rel = strings.TrimPrefix(rel, "./")
	rel = strings.Trim(rel, "/")
	if rel == "" || rel == "." {
		return "", nil
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", ErrPathEscape
		}
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || strings.HasPrefix(cleaned, "../") {
		return "", ErrPathEscape
	}
	return cleaned, nil
}

// Resolve 把库内相对路径解析为真实绝对路径，并确保：
//  1. 结果位于 root 之内；
//  2. 路径上不存在符号链接（默认不跟随，需求 §5.1）。
//
// root 本身允许是符号链接（部署目录常见），会先解析为真实路径。
func Resolve(root, rel string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(realRoot) {
		realRoot, err = filepath.Abs(realRoot)
		if err != nil {
			return "", err
		}
	}

	cleaned, err := CleanRel(rel)
	if err != nil {
		return "", err
	}

	target := realRoot
	if cleaned != "" {
		target = filepath.Join(realRoot, filepath.FromSlash(cleaned))
	}

	// 逐段检查，拒绝符号链接逃逸
	cur := realRoot
	if cleaned != "" {
		for _, seg := range strings.Split(cleaned, "/") {
			cur = filepath.Join(cur, seg)
			info, statErr := os.Lstat(cur)
			if statErr != nil {
				return "", statErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return "", ErrPathEscape
			}
		}
	}

	// 双保险：前缀校验（target 与 realRoot 均已无符号链接）
	if target != realRoot && !strings.HasPrefix(target, realRoot+string(os.PathSeparator)) {
		return "", ErrPathEscape
	}
	return target, nil
}

// ResolveFile 解析并确认目标是一个普通文件
func ResolveFile(root, rel string) (string, os.FileInfo, error) {
	abs, err := Resolve(root, rel)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", nil, err
	}
	if info.IsDir() {
		return "", nil, os.ErrInvalid
	}
	return abs, info, nil
}

// IsVideoFile 判断扩展名是否为受支持视频
func IsVideoFile(name string, exts []string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}

// HasVideoExt 使用默认配置判断
func HasVideoExt(name string) bool {
	return IsVideoFile(name, []string{".mp4", ".mkv", ".mov", ".avi", ".ts", ".m4v", ".webm", ".wmv", ".flv"})
}
