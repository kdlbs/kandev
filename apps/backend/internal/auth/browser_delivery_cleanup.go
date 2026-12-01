package auth

import (
	"net/http"
	"time"

	"github.com/kandev/kandev/internal/auth/store"
)

// BrowserCleanupResponse carries the exact retired-cookie tombstones and the
// proof a later same-origin request must echo to confirm their absence.
type BrowserCleanupResponse struct {
	Challenge string
	Retired   []http.Cookie
}

func (d *BrowserDelivery) ObserveCleanup(r *http.Request, bootstrapSecret string) (BrowserCleanupResponse, error) {
	owner, hashes, err := d.cleanupSnapshot(r, bootstrapSecret)
	if err != nil {
		return BrowserCleanupResponse{}, err
	}
	proof, err := d.service.store.BeginBrowserCleanup(r.Context(), owner, hashes, d.now().UTC())
	if err != nil {
		return BrowserCleanupResponse{}, err
	}
	if proof.ID == "" {
		return BrowserCleanupResponse{}, nil
	}
	retired := make([]http.Cookie, len(proof.Names))
	for i, name := range proof.Names {
		retired[i] = secureBrowserCookie(name, "")
		retired[i].Expires = time.Unix(1, 0).UTC()
		retired[i].MaxAge = -1
	}
	return BrowserCleanupResponse{Challenge: proof.ID, Retired: retired}, nil
}

func (d *BrowserDelivery) ConfirmCleanup(r *http.Request, bootstrapSecret, proof string) error {
	owner, hashes, err := d.cleanupSnapshot(r, bootstrapSecret)
	if err != nil {
		return err
	}
	return d.service.store.ConfirmBrowserCleanup(r.Context(), owner, proof, hashes, d.now().UTC())
}

func (d *BrowserDelivery) cleanupSnapshot(r *http.Request, secret string) (string, map[string]string, error) {
	owner, err := d.proof.Owner(secret)
	if err != nil {
		return "", nil, err
	}
	cookies, envelope, err := d.snapshot(r, owner)
	if err != nil {
		return "", nil, err
	}
	if envelope == "" {
		return "", nil, store.ErrBrowserLeaseRequired
	}
	for name, token := range cookies {
		cookies[name] = HashToken(token)
	}
	return owner, cookies, nil
}
