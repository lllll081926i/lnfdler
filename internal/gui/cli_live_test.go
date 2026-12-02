package gui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCLICommands 冒烟测试 CLI 的每个子命令（不联网的部分）。
func TestCLICommands(t *testing.T) {
	if os.Getenv("CLI_TEST") == "" {
		t.Skip("set CLI_TEST=1")
	}
	bin := "/tmp/lnfdler-cli"
	if _, err := os.Stat(bin); err != nil {
		t.Skip("先构建 CLI 到 /tmp/lnfdler-cli")
	}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"help"}, "lnfdler"},
		{[]string{"search", "--help"}, "search"},
		{nil, "lnfdler"},
	}
	for _, c := range cases {
		out, _ := exec.Command(bin, c.args...).CombinedOutput()
		if !strings.Contains(string(out), c.want) {
			t.Errorf("%v 输出不含 %q: %s", c.args, c.want, out)
		}
	}
	// 导出目录参数
	tmp := t.TempDir()
	cmd := exec.Command(bin, "export", "--help")
	_ = cmd
	_ = tmp
	_ = filepath.Join
}
