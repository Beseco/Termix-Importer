//go:build !windows

package applock

import (
	"errors"
	"time"
)

func SessionLocked() bool        { return false }
func IdleTime() time.Duration    { return 0 }
func RemoteSession() bool        { return false }
func HelloAvailable(string) bool { return false }

type PasswordVerifier struct{}

func (PasswordVerifier) Method() string { return "password" }
func (PasswordVerifier) Verify(uintptr, string) error {
	return errors.New("App-Sperre gibt es nur unter Windows")
}

type HelloVerifier struct{ Helper string }

func (HelloVerifier) Method() string               { return "hello" }
func (HelloVerifier) Verify(uintptr, string) error { return errors.New("nur unter Windows") }
