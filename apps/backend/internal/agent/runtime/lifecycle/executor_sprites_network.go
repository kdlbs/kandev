package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
	"go.uber.org/zap"
)

const spriteV2ExecBridgeScript = `
import os, select, socket, sys
with socket.create_connection(("127.0.0.1", int(sys.argv[1])), timeout=10) as service:
    service.settimeout(None)
    output = sys.stdout.buffer
    output.write(b".")
    output.flush()
    sources = [0, service]
    while True:
        readable, _, _ = select.select(sources, [], [])
        if service in readable:
            data = service.recv(65536)
            if not data:
                break
            output.write(data)
            output.flush()
        if 0 in readable:
            data = os.read(0, 65536)
            if data:
                service.sendall(data)
            else:
                sources.remove(0)
                service.shutdown(socket.SHUT_WR)
`

func (r *SpritesExecutor) setupPortForwarding(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	spriteName, instanceID string,
	remotePort int,
) (int, error) {
	proxy, err := r.createPortForwardingSession(ctx, token, sprite, backend, spriteName, remotePort)
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	previous := r.proxies[instanceID]
	r.proxies[instanceID] = proxy
	r.mu.Unlock()
	if previous != nil && previous != proxy {
		r.closeProxySession(previous)
	}
	return proxy.localPort, nil
}

func (r *SpritesExecutor) createPortForwardingSession(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	spriteName string,
	remotePort int,
) (*SpritesProxySession, error) {
	if backend == spriteBackendV2 {
		if _, err := r.runSpriteCommand(ctx, token, sprite, backend, "true", nil, nil); err != nil {
			return nil, fmt.Errorf("sprite 2 private exec access is unavailable; check token execution permissions: %w", err)
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, fmt.Errorf("failed to open private Sprite 2 listener")
		}
		localPort := listener.Addr().(*net.TCPAddr).Port
		proxyCtx, cancel := context.WithCancel(context.Background())
		proxy := &SpritesProxySession{
			spriteName: spriteName, localPort: localPort, listener: listener,
			done: make(chan struct{}), cancel: cancel,
		}
		r.logger.Debug("setting up private Sprite 2 exec relay",
			zap.Int(MetadataKeyLocalPort, localPort), zap.Int("remote_port", remotePort))
		go r.serveSpriteV2Listener(proxyCtx, token, spriteName, remotePort, proxy)
		return proxy, nil
	}
	if backend != spriteBackendV1 {
		return nil, fmt.Errorf("sprite backend identity is required for port forwarding")
	}
	proxyCtx, cancel := context.WithCancel(context.Background())
	localPort, err := getFreePort()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to get free port: %w", err)
	}
	r.logger.Debug("setting up port forwarding",
		zap.Int(MetadataKeyLocalPort, localPort), zap.Int("remote_port", remotePort))
	session, err := sprite.ProxyPort(proxyCtx, localPort, remotePort)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("port forwarding failed: %w", err)
	}
	return &SpritesProxySession{spriteName: spriteName, localPort: localPort, proxySession: session, cancel: cancel}, nil
}

func (r *SpritesExecutor) serveSpriteV2Listener(
	ctx context.Context,
	token, spriteName string,
	remotePort int,
	proxy *SpritesProxySession,
) {
	defer close(proxy.done)
	defer func() { _ = proxy.listener.Close() }()
	var connectionsMu sync.Mutex
	connections := make(map[net.Conn]struct{})
	var bridges sync.WaitGroup
	go func() {
		<-ctx.Done()
		_ = proxy.listener.Close()
		connectionsMu.Lock()
		for connection := range connections {
			_ = connection.Close()
		}
		connectionsMu.Unlock()
	}()
	for {
		connection, err := proxy.listener.Accept()
		if err != nil {
			break
		}
		connectionsMu.Lock()
		connections[connection] = struct{}{}
		connectionsMu.Unlock()
		bridges.Add(1)
		go func(connection net.Conn) {
			defer bridges.Done()
			defer func() {
				connectionsMu.Lock()
				delete(connections, connection)
				connectionsMu.Unlock()
				_ = connection.Close()
			}()
			r.bridgeSpriteV2Connection(ctx, token, spriteName, remotePort, connection)
		}(connection)
	}
	bridges.Wait()
}

func (r *SpritesExecutor) bridgeSpriteV2Connection(
	ctx context.Context,
	token, spriteName string,
	remotePort int,
	connection net.Conn,
) {
	bridgeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(
		spriteName, "python3", "-c", spriteV2ExecBridgeScript, strconv.Itoa(remotePort),
	)
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return
	}
	if err := cmd.Start(bridgeCtx); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return
	}
	var ready [1]byte
	if _, err := io.ReadFull(stdout, ready[:]); err != nil || ready[0] != '.' {
		cancel()
		_ = connection.Close()
		_ = cmd.Wait()
		return
	}
	requestDone := make(chan error, 1)
	responseDone := make(chan struct{})
	go func() {
		_, err := io.Copy(stdin, connection)
		_ = stdin.Close()
		requestDone <- err
	}()
	go func() {
		_, _ = io.Copy(connection, stdout)
		close(responseDone)
	}()
	select {
	case <-ctx.Done():
	case <-responseDone:
	case err := <-requestDone:
		if err == nil {
			// A half-closed caller can still receive the final service response.
			select {
			case <-ctx.Done():
			case <-responseDone:
			case <-time.After(30 * time.Second):
			}
		}
	}
	cancel()
	_ = connection.Close()
	_ = stdin.Close()
	_ = stdout.Close()
	_ = cmd.Wait()
}

func (r *SpritesExecutor) applyNetworkPolicy(
	ctx context.Context,
	client *sprites.Client,
	token string,
	backend spriteBackend,
	spriteName string,
	req *ExecutorCreateRequest,
) error {
	if req == nil || req.Metadata == nil {
		return nil
	}
	rulesJSON, _ := req.Metadata["sprites_network_policy_rules"].(string)
	if rulesJSON == "" {
		return nil
	}

	policyCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer cancel()
	if backend == spriteBackendV2 {
		var rules []spritesv2.NetworkRule
		if err := json.Unmarshal([]byte(rulesJSON), &rules); err != nil {
			return fmt.Errorf("sprite network policy rules are invalid")
		}
		params := spritesv2.NetworkPolicySetParams{Rules: make([]spritesv2.NetworkRuleParams, 0, len(rules))}
		for _, rule := range rules {
			params.Rules = append(params.Rules, rule.ToParams())
		}
		if len(params.Rules) == 0 {
			return nil
		}
		r.logger.Info("applying network policy from profile", zap.String(MetadataKeySpriteName, spriteName), zap.Int("rule_count", len(params.Rules)))
		_, err := r.newSpritesV2Client(token).Sprites.NetworkPolicy.Set(policyCtx, spriteName, params)
		return err
	}
	if backend != spriteBackendV1 {
		return fmt.Errorf("sprite backend identity is required for network policy")
	}
	var rules []sprites.NetworkPolicyRule
	if err := json.Unmarshal([]byte(rulesJSON), &rules); err != nil {
		return fmt.Errorf("sprite network policy rules are invalid")
	}
	if len(rules) == 0 {
		return nil
	}

	r.logger.Info("applying network policy from profile",
		zap.String(MetadataKeySpriteName, spriteName),
		zap.Int("rule_count", len(rules)))

	return client.UpdateNetworkPolicy(policyCtx, spriteName, &sprites.NetworkPolicy{Rules: rules})
}

func spriteNetworkPolicyError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return fmt.Errorf("required Sprite network policy could not be applied (HTTP %d); check token permissions and profile rules", apiErr.StatusCode)
	}
	var apiV2Err *spritesv2.Error
	if errors.As(err, &apiV2Err) && apiV2Err.StatusCode > 0 {
		return fmt.Errorf("required Sprite network policy could not be applied (HTTP %d); check token permissions and profile rules", apiV2Err.StatusCode)
	}
	var statusCode int
	if strings.HasPrefix(err.Error(), "API returned status ") {
		matched, scanErr := fmt.Sscanf(err.Error(), "API returned status %d:", &statusCode)
		if scanErr == nil && matched == 1 && statusCode > 0 {
			return fmt.Errorf("required Sprite network policy could not be applied (HTTP %d); check token permissions and profile rules", statusCode)
		}
	}
	return fmt.Errorf("required Sprite network policy could not be applied; check token permissions, provider connectivity and profile rules")
}

// getFreePort finds an available local port.
func getFreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}
