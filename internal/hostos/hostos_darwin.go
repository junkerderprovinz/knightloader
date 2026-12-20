package hostos

import "golang.org/x/sys/unix"

func local() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		return ""
	}
	return macName(version)
}
