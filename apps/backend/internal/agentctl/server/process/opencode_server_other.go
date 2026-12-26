//go:build !linux

package process

import "context"

type openCodeServer struct{}

func (m *Manager) captureOpenCodeServers()                   {}
func (m *Manager) reapOpenCodeServers(context.Context) error { return nil }
