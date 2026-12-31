//go:build !linux

package main

// Заглушки, чтобы тесты разбора и конфига шли на ПК разработчика (Windows).

import (
	"net"
	"syscall"
)

func lockFile(string) (func(), error)              { return func() {}, nil }
func sh(string, ...string) (string, error)         { return "", nil }
func tunCreate() error                             { return nil }
func tunDelete()                                   {}
func hasV6() bool                                  { return true }
func rulesCount(string) int                        { return 0 }
func rulesInstall(Conf) (map[string]int, []string) { return nil, nil }
func routesSet(bool)                               {}
func rulesRemove()                                 {}
func fwOK(bool) bool                               { return true }
func fwInstall(bool)                               {}
func fwAPI(int)                                    {}
func wan() string                                  { return "" }
func dialer(int, string) *net.Dialer               { return &net.Dialer{} }
func coreAttr() *syscall.SysProcAttr               { return nil }
func daemonAttr() *syscall.SysProcAttr             { return nil }
func detachSelf()                                  {}
func findProc(func([]string) bool) []int           { return nil }
func kill(int, syscall.Signal)                     {}

func coreRule6Clear() {}
