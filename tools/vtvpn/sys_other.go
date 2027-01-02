//go:build !linux

package main

// Заглушки, чтобы тесты разбора и конфига шли на ПК разработчика (Windows).

import (
	"net"
	"syscall"
	"time"
)

func lockFile(string) (func(), error)      { return func() {}, nil }
func sh(string, ...string) (string, error) { return "", nil }
func tunCreate() error                     { return nil }
func tunDelete()                           {}
func hasV6() bool                          { return true }
func rulesCount(string) int                { return 0 }
func ipcmd(string) error                   { return nil }
func ipOut(string) string                  { return "" }
func appUIDs(string) []int                 { return nil }
func families() []string                   { return []string{"-4", "-6"} }
func rulesClear(string, bool)              {}
func rulesRemove()                         {}
func fwOK(bool) bool                       { return true }
func fwInstall(bool)                       {}
func fwAPI(int)                            {}
func wan() string                          { return "" }
func dialer(int, string) *net.Dialer       { return &net.Dialer{} }
func coreAttr() *syscall.SysProcAttr       { return nil }
func daemonAttr() *syscall.SysProcAttr     { return nil }
func detachSelf()                          {}
func findProc(func([]string) bool) []int   { return nil }
func kill(int, syscall.Signal)             {}

func coreRule6Clear() {}

func bootTime() time.Duration       { return 0 }
func coreSocks() ([]tcpSock, error) { return nil, nil }
func destroySock(tcpSock) error     { return nil }

func tuneSocks(int, map[uint32]keep) error { return nil }
func watchScreen(chan<- bool)              {}
func watchNet(chan<- struct{})             {}
