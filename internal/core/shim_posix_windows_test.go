//go:build windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Git Bash / MSYS2 的 shell 不查 PATHEXT，只有 java.cmd 时裸命令名在 MSYS 终端里
// 就是 command not found。这里固化两份入口都生成，并让可用的 bash 真正查一次。
func TestWindowsShimsAreReachableFromPosixShells(t *testing.T) {
	a := activationFixture(t)
	stub := filepath.Join(t.TempDir(), "vsm-stub.sh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"STUB args=$* home=$VSM_HOME\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.VsmExe = stub
	if err := a.GenerateShims(); err != nil {
		t.Fatal(err)
	}
	posix, err := os.ReadFile(filepath.Join(a.Paths.Shims(), "java"))
	if err != nil {
		t.Fatalf("extension-less shim missing: %v", err)
	}
	if !strings.HasPrefix(string(posix), "#!/bin/sh\nexport VSM_HOME='"+a.Paths.Root+"'") {
		t.Fatalf("posix shim keeps the native home unset: %q", posix)
	}
	if !strings.Contains(string(posix), "exec '"+shellPath(stub)+"' exec java \"$@\"") {
		t.Fatalf("posix shim does not forward to the CLI: %q", posix)
	}
	native, err := os.ReadFile(filepath.Join(a.Paths.Shims(), "java.cmd"))
	if err != nil {
		t.Fatalf("cmd shim missing: %v", err)
	}
	if !strings.HasPrefix(string(native), "@echo off\r\n") {
		t.Fatalf("cmd dispatcher changed: %q", native)
	}
	bash := findMSYSShell(t)
	if bash == "" {
		t.Skip("no Git Bash / MSYS shell available")
	}
	// The shims directory must be reachable through the POSIX PATH form, which is
	// what the Windows user PATH becomes inside Git Bash.
	cmd := exec.Command(bash, "--noprofile", "--norc", "-c", "command -v java && java -version")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "PATH="+shellPath(a.Paths.Shims())+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("posix shell cannot run the shim: %v %s", err, out)
	}
	text := strings.TrimSpace(string(out))
	lines := strings.Split(text, "\n")
	if len(lines) != 2 || !strings.HasSuffix(filepath.ToSlash(lines[0]), "/java") ||
		lines[1] != "STUB args=exec java -version home="+a.Paths.Root {
		t.Fatalf("posix dispatch mismatch: %q", text)
	}
}

// Node 的包管理器需要自己的入口，且卸载最后一个版本时两份文件都要撤掉，
// 否则 Git Bash 里会留下指向空版本的裸命令名。
func TestWindowsPackageShimsCoverBothEntryPoints(t *testing.T) {
	a := activationFixture(t)
	nodeDir := a.Paths.InstallDir("node", "24.13.0")
	if err := os.MkdirAll(nodeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nodeDir, "node.exe"), []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.GenerateShims(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"npm", "npm.cmd", "npx", "npx.cmd"} {
		if _, err := os.Stat(filepath.Join(a.Paths.Shims(), name)); err != nil {
			t.Fatalf("shim %s missing: %v", name, err)
		}
	}
	body, err := os.ReadFile(filepath.Join(a.Paths.Shims(), "npm"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "exec node -- 'npm' \"$@\"") {
		t.Fatalf("npm entry does not dispatch through node: %q", body)
	}
	if err := os.RemoveAll(nodeDir); err != nil {
		t.Fatal(err)
	}
	if err := a.GenerateShims(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"npm", "npm.cmd", "npx", "npx.cmd", "node", "node.cmd"} {
		if _, err := os.Stat(filepath.Join(a.Paths.Shims(), name)); !os.IsNotExist(err) {
			t.Fatalf("shim %s survived the last version removal: %v", name, err)
		}
	}
}

// findMSYSShell 返回一个可执行 POSIX 脚本的 shell：优先 bash.exe 或 PATH 目录下的
// 无扩展名 bash（测试从 Git Bash 里启动时即命中）。System32 的 bash 是 WSL 启动器，
// 它不认识 MSYS 路径，需排除。
func findMSYSShell(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("bash.exe"); err == nil && !strings.Contains(strings.ToLower(p), `system32`) {
		return p
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, name := range []string{"bash", "sh"} {
			candidate := filepath.Join(dir, name)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if root == "" {
			continue
		}
		if candidate := filepath.Join(root, "Git", "bin", "bash.exe"); fileExists(candidate) {
			return candidate
		}
	}
	return ""
}
