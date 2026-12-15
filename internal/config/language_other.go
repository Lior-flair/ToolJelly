//go:build !windows

package config

import (
	"os"
	"strings"
)

func SystemText(chinese, english string) string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang := os.Getenv(key); lang != "" {
			if strings.HasPrefix(lang, "en") {
				return english
			}
			break
		}
	}
	return chinese
}
