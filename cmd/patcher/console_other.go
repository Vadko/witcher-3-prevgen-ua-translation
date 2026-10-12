//go:build !windows

package main

func setupConsole()      {}
func interactive() bool  { return false }
func showError(m string) {}
