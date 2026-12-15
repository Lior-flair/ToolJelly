package config

import "syscall"

// Startup errors occur before the web interface can load its preference.
func SystemText(chinese, english string) string {
	id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3ff == 9 {
		return english
	}
	return chinese
}
