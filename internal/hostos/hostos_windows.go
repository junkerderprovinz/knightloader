package hostos

import (
	"strconv"

	"golang.org/x/sys/windows/registry"
)

func local() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	raw, _, err := key.GetStringValue("CurrentBuild")
	if err != nil {
		return ""
	}
	build, err := strconv.Atoi(raw)
	if err != nil {
		return ""
	}
	return windowsName(build)
}
