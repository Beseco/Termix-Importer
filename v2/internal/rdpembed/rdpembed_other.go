//go:build !windows

package rdpembed

import (
	"errors"
	"os/exec"
)

type Rect struct{ X, Y, W, H int }

type Manager struct{ Parent func() uintptr }

func NewManager(parent func() uintptr) *Manager { return &Manager{Parent: parent} }

func FindWindow(uint32, string) uintptr { return 0 }

type Spec struct {
	Exe            string
	Args           []string
	Stdin          string
	Class          string
	HandleOnStdout bool
}

func (m *Manager) Start(string, Spec, func(), func(string)) error {
	return errors.New("eingebettetes RDP gibt es nur unter Windows")
}
func (m *Manager) SetBounds(string, Rect, bool)              {}
func (m *Manager) HideAll()                                  {}
func (m *Manager) Focus(string)                              {}
func (m *Manager) Close(string)                              {}
func (m *Manager) CloseAll()                                 {}
func (m *Manager) AttachExisting(string, *exec.Cmd, uintptr) {}
