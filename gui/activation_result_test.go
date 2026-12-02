package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"vsm/internal/buildinfo"
	"vsm/internal/core"
)

func TestUnixPathInitReportsShellAndDesktopScope(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell configuration only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("ZDOTDIR", "")
	a := newTestApp(t)
	cli := filepath.Join(t.TempDir(), "vsm")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nprintf '%s\\n' 'vsm "+buildinfo.DisplayVersion()+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c := *a.c()
	c.act.VsmExe = cli
	a.st.Store(&c)
	for _, want := range []string{"added", "exists"} {
		result, err := a.PathInit()
		if err != nil || !result.Verified || result.Status != want || result.Target != filepath.Join(home, ".zshrc") || !strings.Contains(result.ExternalAppsHint, "不会读取终端配置") {
			t.Fatalf("want %s: %+v, %v", want, result, err)
		}
	}
	t.Setenv("ZDOTDIR", cli) // A file cannot contain .zshrc.
	if result, err := a.PathInit(); err == nil || result.Verified || result.ExternalAppsHint != "" {
		t.Fatalf("failed shell setup reported as saved: %+v, %v", result, err)
	}
}

func TestActivationResultRetainsFailedToolDiagnostics(t *testing.T) {
	check := core.CmdActivationCheck{Tools: []core.CmdToolActivation{
		{Tool: "java", Version: "17", Command: `C:\work\java.exe`, Executable: `C:\vsm\installs\java\17\bin\java.exe`, Code: "current-directory-override", Error: "当前目录同名程序", Action: "切换项目目录后重试"},
		{Tool: "node", Passed: true},
	}}
	result := activationResult("exists", "用户启动配置", check, []string{"PowerShell 配置警告"})
	if result.Verified || result.Check == nil || result.Check.Tools[0].Command != check.Tools[0].Command || !strings.Contains(result.Message, "尚未切换成功") || !strings.Contains(result.Message, "PowerShell 配置警告") {
		t.Fatalf("partial failure misreported or diagnostics lost: %+v", result)
	}
	// The Wails return value must carry the failure, rather than losing it to
	// an error response that leaves the frontend with only a transient toast.
	data, err := json.Marshal(result)
	if err != nil || !strings.Contains(string(data), `"verified":false`) || !strings.Contains(string(data), `"code":"current-directory-override"`) || !strings.Contains(string(data), `"action":`) {
		t.Fatalf("failure details missing from frontend response: %s %v", data, err)
	}
	if !strings.Contains(string(data), `"external_apps_hint":`) || !strings.Contains(result.ExternalAppsHint, "完整路径") {
		t.Fatalf("external app guidance missing from partial failure: %+v", result)
	}
}

func TestActivationResultReportsVerifiedRepairAndEmptySelection(t *testing.T) {
	for _, tc := range []struct {
		check core.CmdActivationCheck
		want  string
	}{
		{core.CmdActivationCheck{Passed: true}, "选择工具版本后即可验证"},
		{core.CmdActivationCheck{Passed: true, PathExtRepaired: true, Tools: []core.CmdToolActivation{{Tool: "java", Passed: true}}}, "已自动修复 Windows 命令扩展名设置"},
	} {
		result := activationResult("added", "用户启动配置", tc.check, nil)
		if !result.Verified || result.Check == nil || !strings.Contains(result.Message, tc.want) {
			t.Fatalf("incorrect verification state: %+v", result)
		}
		if !strings.Contains(result.ExternalAppsHint, ".exe") || !strings.Contains(result.ExternalAppsHint, "vsm which") {
			t.Fatalf("external app guidance missing: %+v", result)
		}
	}
}
