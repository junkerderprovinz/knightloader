//go:build !windows && !darwin && !linux

package hostos

func local() string { return "" }
