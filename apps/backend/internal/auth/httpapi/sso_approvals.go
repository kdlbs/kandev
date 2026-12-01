package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/httpmw"
	"github.com/kandev/kandev/internal/user/models"
)

const ssoAPIErrorKey = "error"

// SSODeclaration is host-owned catalog metadata, never a request field.
type SSODeclaration struct {
	store.SSOProviderKey
	Label, Revision string
}

type ssoApprovalHandler struct {
	svc     *auth.Service
	catalog func() []SSODeclaration
	origin  string
	tenant  auth.SSOTenantGuard
}

type ssoApprovalPayload struct {
	PluginID              string              `json:"plugin_id"`
	ProviderID            string              `json:"provider_id"`
	Label                 string              `json:"display_name"`
	Issuer                string              `json:"issuer"`
	AuthorizationEndpoint string              `json:"authorization_endpoint"`
	OrgID                 string              `json:"org_id"`
	SetupDefaultOrg       bool                `json:"setup_default_org"`
	Enabled               bool                `json:"enabled"`
	DefaultRole           string              `json:"default_role"`
	AllowedDomains        []string            `json:"allowed_domains"`
	RoleRules             []store.SSORoleRule `json:"role_rules"`
	SyncRole              bool                `json:"sync_role"`
	TrustUnverifiedEmail  bool                `json:"trust_unverified_email"`
	Revision              int64               `json:"revision"`
	RedirectURI           string              `json:"redirect_uri"`
	ConfirmProviderLoss   bool                `json:"confirm_provider_loss,omitempty"`
}

type ssoRepinPayload struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	ExpectedRevision      int64  `json:"revision"`
	ConfirmLinkRemoval    bool   `json:"confirm_link_removal"`
}

func RegisterSSOApprovalRoutes(router *gin.Engine, svc *auth.Service, catalog func() []SSODeclaration, origin string, tenant auth.SSOTenantGuard) {
	normalized, _ := httpmw.HTTPSOrigin(origin)
	h := ssoApprovalHandler{svc: svc, catalog: catalog, origin: normalized, tenant: tenant}
	base := router.Group("/api/v1/auth/sso/providers", h.authorize)
	base.GET("", h.list)
	base.PUT("/:pluginId/:providerId", h.save)
	base.POST("/:pluginId/:providerId/repin", h.repin)
}

func (h ssoApprovalHandler) authorize(c *gin.Context) {
	if err := h.svc.AuthorizeSSOApproval(c.Request.Context()); err != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{ssoAPIErrorKey: err.Error()})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func (h ssoApprovalHandler) list(c *gin.Context) {
	catalog := h.catalog()
	providers := make([]ssoApprovalPayload, 0, len(catalog))
	for _, entry := range catalog {
		policy, err := h.svc.ReadSSOApproval(c.Request.Context(), entry.SSOProviderKey)
		if errors.Is(err, store.ErrNotFound) {
			policy = store.SSOProviderPolicy{SSOProviderKey: entry.SSOProviderKey, Label: entry.Label, DefaultRole: models.RoleMember}
		} else if err != nil {
			writeSSOApprovalError(c, err)
			return
		}
		providers = append(providers, h.payload(policy))
	}
	c.JSON(http.StatusOK, gin.H{"providers": providers})
}

func (h ssoApprovalHandler) save(c *gin.Context) {
	entry, ok := h.selectedDeclaration(c)
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	var input ssoApprovalPayload
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{ssoAPIErrorKey: "invalid provider policy"})
		return
	}
	policy, err := h.svc.SaveSSOApproval(c.Request.Context(), store.SSOProviderPolicy{
		SSOProviderKey:  entry.SSOProviderKey,
		SSOProviderPins: store.SSOProviderPins{Issuer: input.Issuer, Endpoint: input.AuthorizationEndpoint},
		Label:           input.Label, OrgID: input.OrgID, SetupDefaultOrg: input.SetupDefaultOrg,
		Enabled: input.Enabled, AdapterRevision: entry.Revision, DefaultRole: input.DefaultRole, Revision: input.Revision,
		Admission: store.SSOAdmissionRules{AllowedDomains: input.AllowedDomains, RoleRules: input.RoleRules,
			SyncRole: input.SyncRole, TrustUnverifiedEmail: input.TrustUnverifiedEmail},
	}, h.tenant, input.ConfirmProviderLoss)
	if err != nil {
		writeSSOApprovalError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.payload(policy))
}

func (h ssoApprovalHandler) repin(c *gin.Context) {
	entry, ok := h.selectedDeclaration(c)
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	var input ssoRepinPayload
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{ssoAPIErrorKey: "invalid provider pins"})
		return
	}
	pins := store.SSOProviderPins{Issuer: input.Issuer, Endpoint: input.AuthorizationEndpoint}
	policy, err := h.svc.ReplaceSSOPins(c.Request.Context(), entry.SSOProviderKey, input.ExpectedRevision, pins, input.ConfirmLinkRemoval)
	if err != nil {
		writeSSOApprovalError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.payload(policy))
}

func (h ssoApprovalHandler) selectedDeclaration(c *gin.Context) (SSODeclaration, bool) {
	key := store.SSOProviderKey{PluginID: c.Param("pluginId"), ProviderID: c.Param("providerId")}
	for _, entry := range h.catalog() {
		if entry.SSOProviderKey == key && entry.Revision != "" {
			return entry, true
		}
	}
	return SSODeclaration{}, false
}

func (h ssoApprovalHandler) payload(policy store.SSOProviderPolicy) ssoApprovalPayload {
	var redirect string
	if h.origin != "" {
		redirect = h.origin + "/api/v1/auth/sso/callback/" + policy.PluginID + "/" + policy.ProviderID
	}
	return ssoApprovalPayload{
		PluginID: policy.PluginID, ProviderID: policy.ProviderID, Label: policy.Label, Issuer: policy.Issuer,
		AuthorizationEndpoint: policy.Endpoint, OrgID: policy.OrgID, SetupDefaultOrg: policy.SetupDefaultOrg,
		Enabled: policy.Enabled, DefaultRole: policy.DefaultRole,
		AllowedDomains: policy.Admission.AllowedDomains, RoleRules: policy.Admission.RoleRules,
		SyncRole: policy.Admission.SyncRole, TrustUnverifiedEmail: policy.Admission.TrustUnverifiedEmail,
		Revision: policy.Revision, RedirectURI: redirect,
	}
}

func writeSSOApprovalError(c *gin.Context, err error) {
	status, reason := http.StatusServiceUnavailable, "provider policy is unavailable"
	switch {
	case errors.Is(err, auth.ErrSSOProviderLossMode):
		c.JSON(http.StatusConflict, gin.H{ssoAPIErrorKey: err.Error(), authCodeKey: "sso_provider_loss_restore_all"})
		return
	case errors.Is(err, auth.ErrSSOProviderLossConfirmation):
		c.JSON(http.StatusConflict, gin.H{ssoAPIErrorKey: err.Error(), authCodeKey: "sso_provider_loss_confirmation"})
		return
	}
	switch {
	case errors.Is(err, auth.ErrSSOAuthority), errors.Is(err, auth.ErrOrgUnavailable):
		status, reason = http.StatusForbidden, err.Error()
	case errors.Is(err, auth.ErrValidation):
		status, reason = http.StatusBadRequest, "invalid provider policy"
	case errors.Is(err, store.ErrSSOPinnedPair), errors.Is(err, store.ErrSSORepinConfirmation),
		errors.Is(err, store.ErrSSOPolicyRevision), errors.Is(err, store.ErrSSOPolicyLinkedTenant),
		errors.Is(err, auth.ErrLastSSORecovery):
		status, reason = http.StatusConflict, err.Error()
	case errors.Is(err, store.ErrNotFound):
		status, reason = http.StatusNotFound, "provider policy not found"
	}
	c.JSON(status, gin.H{ssoAPIErrorKey: reason})
}
