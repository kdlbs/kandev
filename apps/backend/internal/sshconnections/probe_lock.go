package sshconnections

import "context"

type probeGate struct {
	token chan struct{}
	users int
}

// A connection's sign-in and its durable result form one ordered operation.
func (s *Service) acquireProbe(ctx context.Context, id string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.probesMu.Lock()
	if s.probes == nil {
		s.probes = make(map[string]*probeGate)
	}
	gate := s.probes[id]
	if gate == nil {
		gate = &probeGate{token: make(chan struct{}, 1)}
		gate.token <- struct{}{}
		s.probes[id] = gate
	}
	gate.users++
	s.probesMu.Unlock()
	unref := func() {
		s.probesMu.Lock()
		defer s.probesMu.Unlock()
		gate.users--
		if gate.users == 0 {
			delete(s.probes, id)
		}
	}
	select {
	case <-ctx.Done():
		unref()
		return nil, ctx.Err()
	case <-gate.token:
	}
	release := func() { gate.token <- struct{}{}; unref() }
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
