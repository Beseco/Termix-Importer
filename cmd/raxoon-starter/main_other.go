//go:build !linux

package main

import "log"

func main() { log.Fatal("Der Starter der Zentrale läuft nur unter Linux (im Container)") }
