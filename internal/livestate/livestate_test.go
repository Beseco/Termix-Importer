package livestate

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The files are real output of Script in Debian 13, Alpine and Rocky Linux 9;
// disks, addresses and sensors were replaced by those of typical servers.
func load(t *testing.T, name string) *State {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	st, err := Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if st.CPU == nil || *st.CPU <= 0 || *st.CPU > 100 || st.Cores != 6 || len(st.Load) != 3 || st.Uptime < 500000 ||
		st.Memory == nil || st.Memory.Total != 8137452*1024 || st.Memory.Used <= 0 || st.Memory.Used >= st.Memory.Total || st.Swap == nil ||
		!strings.HasPrefix(st.Kernel, "6.12") || st.Arch != "x86_64" || st.Hostname != name+"-01" {
		t.Fatalf("%+v", st)
	}
	if len(st.Networks) != 1 || st.Networks[0].Name != "eth0" || st.Networks[0].Rx == nil {
		t.Fatalf("%+v", st.Networks)
	}
	return st
}

func mounts(st *State) string {
	var l []string
	for _, d := range st.Disks {
		l = append(l, d.Mount+":"+d.Type)
	}
	return strings.Join(l, " ")
}

func TestDebian(t *testing.T) {
	st := load(t, "debian")
	if st.OS != "Debian GNU/Linux 13 (trixie)" || mounts(st) != "/:ext4 /boot/efi:vfat /mnt/nas:cifs /srv/Daten Archiv:zfs" {
		t.Fatalf("%s %s", st.OS, mounts(st))
	}
	if d := st.Disks[0]; d.Percent != 43 || d.Total != 102169632*1024 || d.Used != 41200388*1024 {
		t.Fatalf("%+v", d)
	}
	if a := strings.Join(st.Networks[0].Addresses, " "); a != "192.0.2.7 2001:db8::7" {
		t.Fatal(a)
	}
	if len(st.Temperatures) != 4 || st.Temperatures[1] != (Temperature{"coretemp Package id 0", 47}) || st.Temperatures[3].Celsius != 38.85 {
		t.Fatalf("%+v", st.Temperatures)
	}
}

func TestAlpine(t *testing.T) {
	st := load(t, "alpine")
	if !strings.HasPrefix(st.OS, "Alpine Linux v") || mounts(st) != "/:ext4 /boot:ext4" || len(st.Temperatures) != 0 {
		t.Fatalf("%s %s %v", st.OS, mounts(st), st.Temperatures)
	}
	if st.Networks[0].Addresses[0] != "192.0.2.8" {
		t.Fatalf("%+v", st.Networks)
	}
}

func TestRocky(t *testing.T) {
	st := load(t, "rocky")
	if !strings.HasPrefix(st.OS, "Rocky Linux 9") || mounts(st) != "/:xfs /boot:xfs /var:btrfs" || st.Disks[0].Percent != 98 {
		t.Fatalf("%s %s", st.OS, mounts(st))
	}
	if len(st.Temperatures) != 2 || st.Temperatures[1].Name != "coretemp 2" || len(st.Networks[0].Addresses) != 0 {
		t.Fatalf("%+v %+v", st.Temperatures, st.Networks)
	}
}

func TestNotLinux(t *testing.T) {
	for _, out := range []string{"", "'/bin/sh' is not recognized as an internal or external command", "% Invalid input", "Willkommen\n"} {
		if _, err := Parse(out); !errors.Is(err, ErrNotLinux) {
			t.Errorf("%q: %v", out, err)
		}
	}
	if _, err := Parse("@@raxoon system\nFreeBSD\n14.1\namd64\n@@raxoon end\n"); err == nil || !strings.Contains(err.Error(), "FreeBSD") {
		t.Error(err)
	}
	if _, err := Parse("@@raxoon system\nLinux\n6.1\nx86_64\n@@raxoon host\n"); !errors.Is(err, ErrIncomplete) {
		t.Error(err)
	}
}

// Everything but the system can be missing; a greeting before it does not matter.
func TestMissingValues(t *testing.T) {
	st, err := Parse("Hallo\r\n@@raxoon system\r\nLinux\r\n@@raxoon end\r\n")
	if err != nil || st.OS != "Linux" || st.CPU != nil || st.Memory != nil || st.Swap != nil || st.Disks == nil || st.Networks == nil || st.Temperatures == nil || st.Load == nil {
		t.Fatalf("%+v %v", st, err)
	}
}

// A hostile server must not get odd characters or numbers into the view.
func TestHostileOutput(t *testing.T) {
	st, err := Parse("@@raxoon system\nLinux\n6.1\u202e\x1b[31m\nx86\n@@raxoon release\nPRETTY_NAME=\"" + strings.Repeat("ä", 5000) + "\"\n" +
		"@@raxoon first\nNaN 1\ncpu NaN Inf -1 1 1\n@@raxoon load\nNaN Inf -3 1/2 3\n@@raxoon memory\nMemTotal: 99999999999999999999 kB\nSwapTotal: 9223372036854775807 kB\nSwapFree: x\n" +
		"@@raxoon disks\n/dev/a 9223372036854775807 9223372036854775807 -5 999% /x\n@@raxoon temperatures\n99999999|x|y\nNaN|a|b\n" + strings.Repeat("40000|a|b\n", 500) +
		"@@raxoon second\nNaN 1\ncpu 5 5 5 5 5\n@@raxoon end\n")
	if err != nil {
		t.Fatal(err)
	}
	if st.Kernel != "6.1[31m" || len([]rune(st.OS)) != maxText+1 || len(st.Load) != 0 || st.Memory != nil || st.Swap.Total <= 0 || st.Swap.Used < 0 ||
		st.Disks[0].Percent != 100 || st.Disks[0].Total <= 0 || len(st.Temperatures) != maxItems {
		t.Fatalf("%+v", st)
	}
	if st.CPU != nil && (math.IsNaN(*st.CPU) || *st.CPU < 0 || *st.CPU > 100) {
		t.Fatal(*st.CPU)
	}
}

// The script only reads: no sudo, nothing is written, started or stopped.
func TestScriptOnlyReads(t *testing.T) {
	if m := regexp.MustCompile(`(?m)\b(sudo|su|doas|rm|mv|cp|tee|dd|kill|systemctl|service|chmod|chown|mount|umount|curl|wget|eval|exec)\s`).FindString(Script); m != "" {
		t.Fatalf("Befehl %q in der Abfrage", m)
	}
	if rest := strings.ReplaceAll(strings.ReplaceAll(Script, "2>/dev/null", ""), ">/dev/null 2>&1", ""); strings.Contains(rest, ">") {
		t.Fatal("Die Abfrage schreibt in eine Datei")
	}
	if strings.Contains(Script, "%s") || strings.Contains(Script, "{{") {
		t.Fatal("Platzhalter in der Abfrage")
	}
	allowed := map[string]bool{}
	for _, c := range strings.Fields("{ } s limit rates LC_ALL=C export PATH=/usr/sbin:/usr/bin:/sbin:/bin; if then else fi; timeout echo cat head uname grep [ d=$(limit df ip for do done sleep exit command") {
		allowed[c] = true
	}
	for _, part := range regexp.MustCompile(`[;\n]|&&|\|\||\$\(`).Split(Script, -1) {
		f := strings.Fields(part)
		if len(f) == 0 {
			continue
		}
		c := strings.TrimSuffix(f[0], ";")
		if !allowed[c] && !allowed[c+";"] && !strings.HasSuffix(c, "()") && c != "df" && c != "PATH=/usr/sbin:/usr/bin:/sbin:/bin" && !strings.HasPrefix(c, "\"$") && c != "d=" {
			t.Errorf("unbekannter Befehl %q in %q", c, part)
		}
	}
}

// The script on the machine that runs the tests, as the server would get it.
func TestScriptHere(t *testing.T) {
	if _, err := os.Stat("/proc/stat"); err != nil {
		t.Skip("kein Linux")
	}
	cmd := exec.Command(Command)
	cmd.Stdin = strings.NewReader(Script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if st, err := Parse(string(out)); err != nil || st.CPU == nil || st.Memory == nil || len(st.Disks) == 0 {
		t.Fatalf("%v %+v", err, st)
	}
}
