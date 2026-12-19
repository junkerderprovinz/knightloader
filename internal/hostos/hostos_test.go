package hostos

import "testing"

func TestOSReleaseNamesTheSystemAndItsVersion(t *testing.T) {
	for _, c := range []struct {
		name, text, want string
	}{
		{"ubuntu", "PRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\nID=ubuntu\n", "Ubuntu 24.04"},
		{"debian", "PRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\nNAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\n", "Debian GNU/Linux 12"},
		{"fedora unquoted", "NAME=Fedora Linux\nVERSION_ID=41\n", "Fedora Linux 41"},
		{"single quotes", "NAME='openSUSE Tumbleweed'\nVERSION_ID='20241211'\n", "openSUSE Tumbleweed 20241211"},
		{"rolling release without a version", "NAME=\"Arch Linux\"\nID=arch\nBUILD_ID=rolling\n", "Arch Linux"},
		{"comments and blank lines", "# written by the image\n\nNAME=\"Alpine Linux\"\nVERSION_ID=3.21.0\n", "Alpine Linux 3.21.0"},
		{"windows line ends", "NAME=\"Ubuntu\"\r\nVERSION_ID=\"22.04\"\r\n", "Ubuntu 22.04"},
		{"no name", "ID=linux\nVERSION_ID=1\n", ""},
		{"empty", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := fromOSRelease(c.text); got != c.want {
				t.Errorf("fromOSRelease = %q, want %q", got, c.want)
			}
		})
	}
}

func TestWindowsElevenStartsAtBuild22000(t *testing.T) {
	for _, c := range []struct {
		build int
		want  string
	}{
		{19045, "Windows 10"},
		{21999, "Windows 10"},
		{22000, "Windows 11"},
		{26100, "Windows 11"},
	} {
		if got := windowsName(c.build); got != c.want {
			t.Errorf("windowsName(%d) = %q, want %q", c.build, got, c.want)
		}
	}
}

func TestMacOSIsNamedByItsMajorVersion(t *testing.T) {
	for _, c := range []struct{ version, want string }{
		{"15.1", "macOS 15"},
		{"14.7.2", "macOS 14"},
		{"26", "macOS 26"},
		{" 15.2\n", "macOS 15"},
		{"", ""},
	} {
		if got := macName(c.version); got != c.want {
			t.Errorf("macName(%q) = %q, want %q", c.version, got, c.want)
		}
	}
}

func TestAndroidIsNamedByItsRelease(t *testing.T) {
	for _, c := range []struct{ release, want string }{
		{"15\n", "Android 15"},
		{"14", "Android 14"},
		{"\n", ""},
		{"", ""},
	} {
		if got := androidName(c.release); got != c.want {
			t.Errorf("androidName(%q) = %q, want %q", c.release, got, c.want)
		}
	}
}

func TestHostOSNamesTheSystemAContainerRunsOn(t *testing.T) {
	t.Setenv("HOST_OS", "Unraid")
	if got := Name("container"); got != "Unraid" {
		t.Errorf("Name with HOST_OS = %q, want Unraid", got)
	}
}

// A container's os-release describes its image, which says nothing about the
// machine it runs on.
func TestAContainerWithoutHostOSNamesNoSystem(t *testing.T) {
	t.Setenv("HOST_OS", "")
	if got := Name("container"); got != "" {
		t.Errorf("Name in a container = %q, want nothing", got)
	}
}
