//go:build !windows

package main

func checkUpdate() bool           { return false }
func migrate(from, to string) int { return 1 }
