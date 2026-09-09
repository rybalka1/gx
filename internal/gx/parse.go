package gx

import (
	"fmt"
	"strings"
)

func nonEmptyLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func normalizeOS(osName string) string {
	switch strings.ToLower(strings.TrimSpace(osName)) {
	case "linux":
		return "linux"
	case "darwin":
		return "macos"
	default:
		return strings.ToLower(strings.TrimSpace(osName))
	}
}

func normalizeArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	default:
		return strings.ToLower(strings.TrimSpace(arch))
	}
}

func parseZMXVersion(output string) (string, error) {
	for _, line := range nonEmptyLines(output) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "zmx" {
			return fields[1], nil
		}
	}
	return "", fmt.Errorf("cannot parse zmx version from output: %q", output)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
