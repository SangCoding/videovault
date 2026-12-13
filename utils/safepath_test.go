package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanRel(t *testing.T) {
	valid := []struct{ in, want string }{
		{"", ""},
		{"/", ""},
		{"./", ""},
		{"产品培训/EMS", "产品培训/EMS"},
		{"产品培训/", "产品培训"},
		{"a b/c.mp4", "a b/c.mp4"},
		{"./a/b", "a/b"},
	}
	for _, tc := range valid {
		got, err := CleanRel(tc.in)
		if err != nil {
			t.Errorf("CleanRel(%q) 返回错误: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("CleanRel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"/etc/passwd",
		"/产品培训",
		"..",
		"../etc",
		"a/../../b",
		"a/../b",
		"./../x",
		"a//b",
		"a\x00b",
	}
	for _, in := range invalid {
		if _, err := CleanRel(in); err == nil {
			t.Errorf("CleanRel(%q) 应当被拒绝", in)
		}
	}
}

func TestResolveWithinRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "产品培训", "EMS"), 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(root, "产品培训", "EMS", "介绍 视频.mp4")
	if err := os.WriteFile(video, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Resolve(root, "产品培训/EMS/介绍 视频.mp4")
	if err != nil {
		t.Fatalf("Resolve 有效路径失败: %v", err)
	}
	want, _ := filepath.EvalSymlinks(video)
	if got != want {
		t.Errorf("Resolve = %q, want %q", got, want)
	}

	if _, _, err := ResolveFile(root, "产品培训/EMS/介绍 视频.mp4"); err != nil {
		t.Errorf("ResolveFile 普通文件失败: %v", err)
	}

	if _, _, err := ResolveFile(root, "产品培训"); err == nil {
		t.Error("ResolveFile 不应接受目录")
	}

	if _, err := Resolve(root, "../../etc/passwd"); err == nil {
		t.Error("Resolve 应拒绝越界相对路径")
	}
	if _, err := Resolve(root, "/etc/passwd"); err == nil {
		t.Error("Resolve 应拒绝绝对路径")
	}
}

func TestResolveRejectsSymlink(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.mp4")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	link := filepath.Join(root, "link.mp4")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("当前系统不支持符号链接: %v", err)
	}
	linkDir := filepath.Join(root, "linkdir")
	if err := os.Symlink(outside, linkDir); err != nil {
		t.Fatal(err)
	}

	if _, err := Resolve(root, "link.mp4"); err == nil {
		t.Error("Resolve 应拒绝指向外部文件的符号链接")
	}
	if _, err := Resolve(root, "linkdir/secret.mp4"); err == nil {
		t.Error("Resolve 应拒绝通过符号链接目录访问外部文件")
	}
}

func TestIsVideoFile(t *testing.T) {
	exts := []string{".mp4", ".mkv"}
	if !IsVideoFile("A.MP4", exts) {
		t.Error("扩展名判断应忽略大小写")
	}
	if IsVideoFile("a.txt", exts) {
		t.Error("非视频扩展名不应通过")
	}
}
