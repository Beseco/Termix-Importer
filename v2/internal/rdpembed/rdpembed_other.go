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

func (m *Manager) Start(string, []string, func(), func(error)) error {
	return errors.New("eingebettetes RDP gibt es nur unter Windows")
}
func (m *Manager) SetBounds(string, Rect, bool)              {}
func (m *Manager) Focus(string)                              {}
func (m *Manager) Close(string)                              {}
func (m *Manager) CloseAll()                                 {}
func (m *Manager) AttachExisting(string, *exec.Cmd, uintptr) {}
