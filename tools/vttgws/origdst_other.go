//go:build !linux

package main

import (
	"errors"
	"net"
	"syscall"
)

func origDst(c *net.TCPConn) (*net.TCPAddr, error) { return nil, errors.New("только Linux") }

func bindDev(dev string) func(network, address string, c syscall.RawConn) error { return nil }

func markSock(mark int) func(network, address string, c syscall.RawConn) error { return nil }
