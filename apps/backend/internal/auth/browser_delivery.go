package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/httpcookie"
)

var ErrBrowserCredentialMissing = errors.New("auth: current browser credential is missing")
var ErrBrowserIdentityMismatch = errors.New("auth: saved browser identity does not match the binding")

const browserLeaseRenewalMargin = time.Hour

type BrowserDelivery struct {
	proof     BrowserBindingProof
	namespace httpcookie.BrowserNamespace
	service   *Service
	now       func() time.Time
	legacy    string
}

type BrowserAdmission struct {
	Identity authn.Identity
	owner    string
	revision int64
	hash     string
	name     string
}

func NewBrowserDelivery(svc *Service, key []byte, origin string) (*BrowserDelivery, error) {
	if svc.SessionTTL()+browserLeaseRenewalMargin >= store.BrowserLeaseMaxAge {
		return nil, store.ErrBrowserLeaseRequired
	}
	proof, err := NewBrowserBindingProof(key, origin)
	if err != nil {
		return nil, err
	}
	uri, err := url.Parse(proof.origin)
	if err != nil {
		return nil, err
	}
	port := uint64(443)
	if uri.Port() != "" {
		port, _ = strconv.ParseUint(uri.Port(), 10, 16)
	}
	return &BrowserDelivery{
		proof: proof, namespace: httpcookie.NewBrowserNamespace(uint16(port), svc.CookieName()), service: svc, now: time.Now,
		legacy: svc.CanonicalLegacyCookieName(uri.Host),
	}, nil
}

// BeginBinding establishes or renews only the stable binding cookie. The caller
// must enforce same-origin, non-form POST semantics before entering this method.
func (d *BrowserDelivery) BeginBinding(r *http.Request, bootstrapSecret string) (*http.Cookie, error) {
	owner, err := d.proof.Owner(bootstrapSecret)
	if err != nil {
		return nil, err
	}
	_, _, err = d.snapshot(r, owner)
	if err != nil {
		return nil, err
	}
	leaseID, err := d.service.store.IssueBrowserLease(r.Context(), owner, d.now().UTC())
	if err != nil {
		return nil, err
	}
	cookie := secureBrowserCookie(d.namespace.BindingName(), d.proof.Seal(owner, leaseID))
	cookie.MaxAge = int(store.BrowserLeaseMaxAge.Seconds())
	return &cookie, nil
}

// AdmitReadback confirms only the presented lease for the SPA's saved identity.
// This proof does not touch application credentials or fall back to a PAT.
func (d *BrowserDelivery) AdmitReadback(r *http.Request, bootstrapSecret string) (BrowserAdmission, error) {
	owner, err := d.proof.Owner(bootstrapSecret)
	if err != nil {
		return BrowserAdmission{}, err
	}
	cookies, lease, err := d.snapshot(r, owner)
	if errors.Is(err, ErrBrowserBindingProof) && d.isPairedIdentityMismatch(r, owner) {
		return BrowserAdmission{}, ErrBrowserIdentityMismatch
	}
	if err != nil {
		return BrowserAdmission{}, err
	}
	if lease == "" {
		return BrowserAdmission{}, store.ErrBrowserLeaseRequired
	}
	now := d.now().UTC()
	confirmed, err := d.service.store.ConfirmBrowserLease(r.Context(), owner, lease, now)
	if err != nil {
		return BrowserAdmission{}, err
	}
	if confirmed.LeaseUntil.Before(now.Add(d.service.SessionTTL() + browserLeaseRenewalMargin)) {
		return BrowserAdmission{}, store.ErrBrowserLeaseRequired
	}
	return d.readAdmission(r.Context(), owner, confirmed, cookies, now)
}

func (d *BrowserDelivery) isPairedIdentityMismatch(r *http.Request, owner string) bool {
	presentedOwner, err := d.navigationOwner(r)
	if err != nil || sameBrowserProof(owner, presentedOwner) {
		return false
	}
	_, _, err = d.snapshot(r, presentedOwner)
	return err == nil
}

// AdmitNavigation captures a predecessor before adapter I/O. Top-level
// navigations present the signed browser envelope, not IndexedDB material.
func (d *BrowserDelivery) AdmitNavigation(r *http.Request) (BrowserAdmission, error) {
	owner, err := d.navigationOwner(r)
	if err != nil {
		return BrowserAdmission{}, err
	}
	cookies, _, err := d.snapshot(r, owner)
	if err != nil {
		return BrowserAdmission{}, err
	}
	now := d.now().UTC()
	confirmed, err := d.service.store.BrowserOwner(r.Context(), owner, now)
	if err != nil {
		if errors.Is(err, store.ErrBrowserLeaseRequired) {
			return BrowserAdmission{}, err
		}
		return BrowserAdmission{}, d.service.lookupUnavailable("session", "browser_owner", err)
	}
	admission, err := d.readAdmission(r.Context(), owner, confirmed, cookies, now)
	if err != nil || confirmed.Revision != 0 {
		return admission, err
	}
	legacy, err := httpcookie.ExactCookieValue(r, d.legacy)
	if err != nil {
		return BrowserAdmission{}, ErrBrowserBindingProof
	}
	identity, ok, err := d.service.ReadSessionToken(r.Context(), legacy)
	if err != nil {
		return BrowserAdmission{}, err
	}
	if ok {
		admission.Identity, admission.name, admission.hash = identity, d.legacy, HashToken(legacy)
	}
	return admission, nil
}

func (d *BrowserDelivery) navigationOwner(r *http.Request) (string, error) {
	value, err := httpcookie.ExactCookieValue(r, d.namespace.BindingName())
	if err != nil {
		return "", ErrBrowserBindingProof
	}
	if value == "" {
		return "", store.ErrBrowserLeaseRequired
	}
	owner, _, err := d.proof.Open(value)
	return owner, err
}

func (d *BrowserDelivery) readAdmission(ctx context.Context, owner string, confirmed store.BrowserOwner, cookies map[string]string, now time.Time) (BrowserAdmission, error) {
	admission := BrowserAdmission{owner: owner, revision: confirmed.Revision}
	if confirmed.SessionID == "" {
		return admission, nil
	}
	slot, err := d.service.store.ReadBrowserSlot(ctx, owner, now)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return BrowserAdmission{}, ErrBrowserCredentialMissing
		}
		return BrowserAdmission{}, d.service.lookupUnavailable("session", "browser_slot", err)
	}
	token := cookies[slot.Name]
	hash := HashToken(token)
	if token == "" || !sameBrowserProof(hash, slot.TokenHash) || slot.Revision != confirmed.Revision {
		return BrowserAdmission{}, ErrBrowserCredentialMissing
	}
	session, err := d.service.store.GetSessionByTokenHash(ctx, hash)
	if errors.Is(err, store.ErrNotFound) {
		return BrowserAdmission{}, ErrBrowserCredentialMissing
	}
	if err != nil {
		return BrowserAdmission{}, d.service.lookupUnavailable("session", "session_read", err)
	}
	identity, ok, err := d.service.verifySessionRecord(ctx, session, "", true)
	if err != nil {
		return BrowserAdmission{}, err
	}
	if !ok || identity.SessionID != slot.SessionID {
		return BrowserAdmission{}, ErrBrowserCredentialMissing
	}
	admission.Identity, admission.name, admission.hash = identity, slot.Name, hash
	return admission, nil
}

// Commit creates one new slot from the captured browser snapshot, never by
// re-admitting the callback's cookies. The caller supplies its fenced account
// mutation; either both writes commit or neither does.
func (d *BrowserDelivery) Commit(r *http.Request, admission BrowserAdmission, userID, userAgent, ip string, apply func(context.Context, *sqlx.Tx) error) (*http.Cookie, error) {
	cookies, lease, err := d.snapshot(r, admission.owner)
	if err != nil {
		return nil, err
	}
	if lease == "" || admission.owner == "" {
		return nil, store.ErrBrowserPredecessorChanged
	}
	if err := d.verifyPresentedPredecessor(r, admission, cookies); err != nil {
		return nil, err
	}
	now := d.now().UTC()
	token, hash, err := GenerateSessionToken()
	if err != nil {
		return nil, err
	}
	session := store.Session{
		UserID: userID, TokenHash: hash, CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(d.service.SessionTTL()), UserAgent: userAgent, IP: ip,
	}
	name := d.namespace.SlotName(admission.owner, uint64(admission.revision)+1)
	if _, err := d.service.store.CommitBrowserCredential(r.Context(), admission.owner, admission.revision, admission.hash, &session, name, d.now, apply); err != nil {
		return nil, err
	}
	cookie := secureBrowserCookie(name, token)
	cookie.Expires = session.ExpiresAt
	return &cookie, nil
}

func (d *BrowserDelivery) verifyPresentedPredecessor(r *http.Request, admission BrowserAdmission, cookies map[string]string) error {
	if admission.name != "" && admission.name != d.legacy {
		if !sameBrowserProof(HashToken(cookies[admission.name]), admission.hash) {
			return store.ErrBrowserPredecessorChanged
		}
		return nil
	}
	legacy, err := httpcookie.ExactCookieValue(r, d.legacy)
	if err != nil {
		return ErrBrowserBindingProof
	}
	if admission.name == d.legacy {
		if sameBrowserProof(HashToken(legacy), admission.hash) {
			return nil
		}
		return store.ErrBrowserPredecessorChanged
	}
	if admission.revision == 0 && legacy != "" {
		_, valid, err := d.service.ReadSessionToken(r.Context(), legacy)
		if err != nil {
			return err
		}
		if valid {
			return store.ErrBrowserPredecessorChanged
		}
	}
	return nil
}

func (d *BrowserDelivery) snapshot(r *http.Request, owner string) (map[string]string, string, error) {
	var matching map[string]string
	var leaseID string
	seenBinding := false
	for _, header := range r.Header.Values("Cookie") {
		cookies, err := http.ParseCookie(header)
		if err != nil {
			return nil, "", ErrBrowserBindingProof
		}
		for _, cookie := range cookies {
			if cookie.Name == d.namespace.BindingName() {
				current, lease, err := d.proof.Open(cookie.Value)
				if seenBinding || err != nil || !sameBrowserProof(owner, current) {
					return nil, "", ErrBrowserBindingProof
				}
				leaseID, seenBinding = lease, true
				continue
			}
			if !d.namespace.IsCredentialName(cookie.Name) {
				continue
			}
			if _, duplicate := matching[cookie.Name]; duplicate || !d.namespace.OwnsSlotName(cookie.Name, owner) {
				return nil, "", ErrBrowserBindingProof
			}
			if matching == nil {
				matching = make(map[string]string)
			}
			matching[cookie.Name] = cookie.Value
		}
	}
	if !seenBinding && len(matching) != 0 {
		return nil, "", ErrBrowserBindingProof
	}
	return matching, leaseID, nil
}

func secureBrowserCookie(name, token string) http.Cookie {
	return http.Cookie{Name: name, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func sameBrowserProof(got, expected string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}
