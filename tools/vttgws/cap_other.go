//go:build !linux

package main

import "fmt"

func capRun(devs, clients string, sec int) { fmt.Println("захват: только Linux") }
