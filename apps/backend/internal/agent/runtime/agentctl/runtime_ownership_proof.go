package client

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/ownershipproof"
)

// ErrOwnershipUnproven reports that the endpoint answered a challenge without
// showing that it holds the control credential.
var ErrOwnershipUnproven = errors.New("agentctl control server did not prove ownership")

// ProvenControlClient serves the loops that keep calling an adopted control
// server. Whatever holds the endpoint can repeat the server's identity, so the
// credential is sent only after a fresh challenge has been answered.
type ProvenControlClient struct {
	anonymous     *ControlClient
	authenticated *ControlClient
	credential    string
	binding       string
}

// NewProvenControlClient targets the server at host:port that must hold
// credential for the installation identified by binding.
func NewProvenControlClient(host string, port int, log *logger.Logger, credential, binding string) *ProvenControlClient {
	return &ProvenControlClient{
		anonymous:     NewControlClient(host, port, log),
		authenticated: NewControlClient(host, port, log, WithControlAuthToken(credential)),
		credential:    credential,
		binding:       binding,
	}
}

func (c *ProvenControlClient) Health(ctx context.Context) error {
	return c.anonymous.Health(ctx)
}

func (c *ProvenControlClient) GetIdentity(ctx context.Context) (*IdentityInfo, error) {
	return c.anonymous.GetIdentity(ctx)
}

func (c *ProvenControlClient) GetServerDetails(ctx context.Context) (*ServerDetails, error) {
	if err := c.prove(ctx); err != nil {
		return nil, err
	}
	return c.authenticated.GetServerDetails(ctx)
}

func (c *ProvenControlClient) ClaimOwnership(ctx context.Context) error {
	if err := c.prove(ctx); err != nil {
		return err
	}
	return c.authenticated.ClaimOwnership(ctx)
}

func (c *ProvenControlClient) prove(ctx context.Context) error {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return err
	}
	challenge := hex.EncodeToString(random)
	proofs, err := c.anonymous.ProveOwnership(ctx, challenge)
	if err != nil {
		return err
	}
	if !ownershipproof.Matches(c.credential, challenge, c.binding, proofs) {
		return ErrOwnershipUnproven
	}
	return nil
}
