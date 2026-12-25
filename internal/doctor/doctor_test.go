package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/local/warplink/internal/engine"
)

func TestDoctorChecksReadOnlyAndZapretFix(t *testing.T) {
	dir := t.TempDir()
	zapretDir := filepath.Join(dir, "zapret-discord-youtube-test")
	listsDir := filepath.Join(zapretDir, "lists")
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ipsetFile := filepath.Join(listsDir, "ipset-exclude-user.txt")
	listFile := filepath.Join(listsDir, "list-exclude-user.txt")
	if err := os.WriteFile(ipsetFile, []byte("1.2.3.4/32\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(listFile, []byte("example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := Environment{
		HostDir:      filepath.Join(dir, "host"),
		HostBasePort: 47989, // triggers warn
		RadminIP:     "26.148.178.180",
		IsRadmin:     true,
		ZapretRoots:  []string{zapretDir},
		Runtime: engine.RuntimeStatus{
			ViGEmBusInstalled: true,
			SudoVDAInstalled:  false,
		},
	}

	rep := Run(env)
	if rep.TotalCount != 7 {
		t.Fatalf("expected 7 checks, got %d", rep.TotalCount)
	}
	// Read-only Run must NOT modify zapret files.
	raw, _ := os.ReadFile(ipsetFile)
	if strings.Contains(string(raw), "26.0.0.0/8") {
		t.Fatalf("read-only Run modified zapret file!")
	}

	// Fix zapret adds both lines idempotently without duplicates.
	if _, err := Fix(env, "zapret"); err != nil {
		t.Fatalf("Fix(zapret) failed: %v", err)
	}
	if _, err := Fix(env, "zapret"); err != nil {
		t.Fatalf("second Fix(zapret) failed: %v", err)
	}
	rawIP, _ := os.ReadFile(ipsetFile)
	if strings.Count(string(rawIP), "26.0.0.0/8") != 1 {
		t.Fatalf("expected exactly one 26.0.0.0/8 entry, got:\n%s", string(rawIP))
	}
	rawList, _ := os.ReadFile(listFile)
	if strings.Count(string(rawList), "radmin-vpn.com") != 1 {
		t.Fatalf("expected exactly one radmin-vpn.com entry, got:\n%s", string(rawList))
	}
}
