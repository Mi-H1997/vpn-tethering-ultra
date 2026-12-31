//go:build !linux

package main

import (
	"errors"
	"net"
)

func origDst(c *net.TCPConn) (*net.TCPAddr, error) { return nil, errors.New("только Linux") }
