package actioninstall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestInstall_WindowsUnpacksWithWhatTheRunnerHas: GitHub's Windows image
// dropped unzip in late 2026 and every install on windows-latest failed with
// "unzip: command not found". Windows ships a tar.exe that reads zips, but
// Git Bash finds its own GNU tar first, which does not, so the script has to
// name the system one by path.
func TestInstall_WindowsUnpacksWithWhatTheRunnerHas(t *testing.T) {
	// Stands in for either unpacker: last argument is the target directory.
	const unpack = `echo "$0" >> "$UNPACK_LOG"
for dir; do :; done
printf '#!/bin/sh\necho git-clarity 1.2.3\n' > "$dir/git-clarity.exe"
chmod +x "$dir/git-clarity.exe"
`
	for _, tc := range []struct {
		name     string
		hasUnzip bool
		want     string
	}{
		{"unzip is used where it exists", true, "unzip"},
		{"the system tar.exe is used where it does not", false, "tar.exe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			// A PATH holding only what the script needs, so the machine
			// running this test cannot lend it an unzip.
			for _, tool := range []string{"sh", "basename", "mkdir", "mktemp", "rm", "chmod"} {
				real, err := exec.LookPath(tool)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(bin, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(real, filepath.Join(bin, tool)); err != nil {
					t.Fatal(err)
				}
			}
			writeScript(t, filepath.Join(bin, "curl"), "exit 0\n")
			writeScript(t, filepath.Join(bin, "tar"), "echo 'GNU tar cannot read a zip' >&2; exit 2\n")
			if tc.hasUnzip {
				writeScript(t, filepath.Join(bin, "unzip"), unpack)
			}
			writeScript(t, filepath.Join(root, "Windows", "System32", "tar.exe"), unpack)

			bash, err := exec.LookPath("bash")
			if err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(root, "unpack.log")
			cmd := exec.Command(bash, scriptPath(t))
			cmd.Env = []string{
				"PATH=" + bin,
				"SYSTEMROOT=" + filepath.Join(root, "Windows"),
				"RUNNER_OS=Windows", "RUNNER_ARCH=X64",
				"RUNNER_TOOL_CACHE=" + filepath.Join(root, "cache"),
				"INPUT_VERSION=v1.2.3",
				"UNPACK_LOG=" + log,
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("install failed: %v\n%s", err, out)
			}
			used, _ := os.ReadFile(log)
			if got := filepath.Base(strings.TrimSpace(string(used))); got != tc.want {
				t.Errorf("unpacked with %q, want %q", got, tc.want)
			}
		})
	}
}
