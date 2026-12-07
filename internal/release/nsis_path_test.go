package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// nsisMaxStrLen is NSIS_MAX_STRLEN of the stock makensis build: every NSIS
// string, including a command line built in a variable, is cut at this size.
const nsisMaxStrLen = 1024

func readNSIS(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "packaging", "windows", "nexus.nsi"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// pathCommands returns the PowerShell command lines the installer runs to add
// and remove $INSTDIR, with the PATH_PS define expanded.
func pathCommands(t *testing.T, nsi string) map[string]string {
	t.Helper()
	define := regexp.MustCompile("(?m)^!define PATH_PS `(.*)`$").FindStringSubmatch(nsi)
	if define == nil {
		t.Fatal("nexus.nsi must define PATH_PS, the PowerShell prefix that edits the user PATH")
	}
	commands := map[string]string{}
	for _, fn := range []string{"AddToUserPath", "RemoveFromUserPath"} {
		body := regexp.MustCompile(`(?s)Function (?:un\.)?` + fn + `\n(.*?)FunctionEnd`).FindStringSubmatch(nsi)
		if body == nil {
			t.Fatalf("nexus.nsi must define %s", fn)
		}
		call := regexp.MustCompile("nsExec::ExecToLog `\\$\\{PATH_PS\\}(.*)`").FindStringSubmatch(body[1])
		if call == nil {
			t.Fatalf("%s must run ${PATH_PS} through nsExec", fn)
		}
		commands[fn] = define[1] + call[1]
	}
	return commands
}

// Regression: ReadRegStr returned "" for a user PATH longer than 1024
// characters and the installer then wrote $INSTDIR as the entire PATH.
func TestNSISNeverHoldsUserPathInNSISStrings(t *testing.T) {
	nsi := readNSIS(t)
	for _, forbidden := range []string{
		`ReadRegStr $0 HKCU "Environment" "Path"`,
		`WriteRegExpandStr HKCU "Environment" "Path"`,
	} {
		if strings.Contains(nsi, forbidden) {
			t.Errorf("nexus.nsi must not edit PATH in NSIS strings (limited to %d chars): found %q", nsisMaxStrLen, forbidden)
		}
	}
	for fn, cmd := range pathCommands(t, nsi) {
		if !strings.Contains(cmd, "DoNotExpandEnvironmentNames") {
			t.Errorf("%s must read the raw PATH so %%VAR%% entries survive", fn)
		}
		if !strings.Contains(cmd, "$$ErrorActionPreference='Stop'") {
			t.Errorf("%s must stop on the first error so a failure never writes PATH", fn)
		}
		// $SYSDIR expands to at most C:\Windows\SysWOW64 (19 chars vs 7).
		if n := len(cmd) + 32; n >= nsisMaxStrLen {
			t.Errorf("%s command is %d chars once expanded; NSIS cuts strings at %d", fn, n, nsisMaxStrLen)
		}
	}
}

// Runs the installer's own PowerShell against a scratch registry key with a
// PATH far over 1024 characters.
func TestNSISPathScriptKeepsLongPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("runs the installer's PowerShell against the Windows registry")
	}
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		t.Skipf("powershell.exe not found: %v", err)
	}
	commands := pathCommands(t, readNSIS(t))

	key := `Software\IAProNexusTest\PathScript`
	t.Cleanup(func() { _ = exec.Command("reg", "delete", `HKCU\Software\IAProNexusTest`, "/f").Run() })

	run := func(fn, instDir string) {
		t.Helper()
		cmd := commands[fn]
		cmd = strings.Replace(cmd, "CreateSubKey('Environment')", "CreateSubKey('"+key+"')", 1)
		cmd = strings.ReplaceAll(cmd, "$$", "$")
		start := strings.Index(cmd, `-Command "`)
		script := strings.TrimSuffix(cmd[start+len(`-Command "`):], `"`)
		c := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
		c.Env = append(os.Environ(), "NEXUS_INSTDIR="+instDir)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", fn, err, out)
		}
	}
	read := func() string {
		out, err := exec.Command(powershell, "-NoProfile", "-Command",
			"[Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('"+key+"').GetValue('Path','',[Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimRight(string(out), "\r\n")
	}

	var entries []string
	for i := 0; len(strings.Join(entries, ";")) < 2*nsisMaxStrLen; i++ {
		entries = append(entries, `C:\Tools\some-long-tool-directory-name\bin`+strings.Repeat("x", i%7))
	}
	entries = append(entries, `%USERPROFILE%\bin`)
	original := strings.Join(entries, ";")
	if out, err := exec.Command("reg", "add", `HKCU\`+key, "/v", "Path", "/t", "REG_EXPAND_SZ", "/d", original, "/f").CombinedOutput(); err != nil {
		t.Fatalf("seed: %v\n%s", err, out)
	}

	instDir := `C:\Users\Jane O'Brien\AppData\Local\Programs\IAPro Nexus`
	run("AddToUserPath", instDir)
	if got, want := read(), original+";"+instDir; got != want {
		t.Fatalf("after install PATH has %d chars, want %d (original + install dir)", len(got), len(want))
	}
	run("AddToUserPath", instDir+`\`)
	if got := read(); strings.Count(got, instDir) != 1 {
		t.Fatalf("reinstall duplicated the install dir")
	}
	run("RemoveFromUserPath", instDir)
	if got := read(); got != original {
		t.Fatalf("after uninstall PATH has %d chars, want the original %d", len(got), len(original))
	}
}
