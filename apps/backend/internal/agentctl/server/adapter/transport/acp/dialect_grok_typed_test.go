package acp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	grokTypedModelA = "grok-4.7"
	grokTypedModelB = "grok-4.5"
	grokFastID      = "fast"
)

func typedSelect(id string, category acp.SessionConfigOptionCategory, current string, values ...string) acp.SessionConfigOption {
	choices := make(acp.SessionConfigSelectOptionsUngrouped, 0, len(values))
	for _, value := range values {
		choices = append(choices, acp.SessionConfigSelectOption{
			Value: acp.SessionConfigValueId(value), Name: value,
		})
	}
	option := &acp.SessionConfigOptionSelect{
		Type: "select", Id: acp.SessionConfigId(id), Name: id,
		CurrentValue: acp.SessionConfigValueId(current),
		Options:      acp.SessionConfigSelectOptions{Ungrouped: &choices},
	}
	if category != "" {
		option.Category = &category
	}
	return acp.SessionConfigOption{Select: option}
}

func typedModel(current string) acp.SessionConfigOption {
	return typedSelect("model", acp.SessionConfigOptionCategoryModel, current, grokTypedModelA, grokTypedModelB)
}

func typedEffort(current string) acp.SessionConfigOption {
	return typedSelect("reasoning_effort", acp.SessionConfigOptionCategory("thought_level"), current, "low", "high")
}

type typedGrokConn struct {
	configReqs []acp.SetSessionConfigOptionRequest
	legacyReqs []acp.UnstableSetSessionModelRequest
	response   []acp.SessionConfigOption
	configErr  error
	legacyErr  error
}

func (c *typedGrokConn) SetSessionConfigOption(
	_ context.Context, req acp.SetSessionConfigOptionRequest,
) (acp.SetSessionConfigOptionResponse, error) {
	c.configReqs = append(c.configReqs, req)
	if c.configErr != nil {
		return acp.SetSessionConfigOptionResponse{}, c.configErr
	}
	return acp.SetSessionConfigOptionResponse{ConfigOptions: c.response}, nil
}

func (c *typedGrokConn) UnstableSetSessionModel(
	_ context.Context, req acp.UnstableSetSessionModelRequest,
) (acp.UnstableSetSessionModelResponse, error) {
	c.legacyReqs = append(c.legacyReqs, req)
	return acp.UnstableSetSessionModelResponse{}, c.legacyErr
}

func reasoningModels() []modelInfo {
	meta := func() map[string]any {
		return map[string]any{
			"supportsReasoningEffort": true,
			"reasoningEfforts":        []any{"low", "high"},
		}
	}
	return []modelInfo{
		{ModelId: grokTypedModelA, Meta: meta()},
		{ModelId: grokTypedModelB, Meta: meta()},
	}
}

func typedGrokAdapter(t *testing.T, options ...acp.SessionConfigOption) *Adapter {
	t.Helper()
	models := reasoningModels()
	config := newGrokACPDialect().sessionConfigOptions(nil, options, models, grokTypedModelA)
	return grokAdapterWithModels(t, models, config)
}

func optionIDs(options []streams.ConfigOption) []string {
	ids := make([]string, 0, len(options))
	for _, option := range options {
		ids = append(ids, option.ID)
	}
	return ids
}

func setTypedOption(t *testing.T, a *Adapter, conn *typedGrokConn, configID, value string) error {
	t.Helper()
	rpc, err := a.dialect.configRequest(dialectConfigChange{
		sessionID: a.sessionID, configID: configID, value: value,
		models: a.availableModels, config: a.availableConfigOptions,
	})
	if err != nil {
		return err
	}
	request := configOptionApplyRequest{
		conn: conn, sessionID: a.sessionID, configID: configID, value: value,
		cachedModels: a.availableModels, cachedConfig: cloneConfigOptions(a.availableConfigOptions),
		generation: a.beginConfigChange(),
	}
	if rpc != nil {
		_, err = a.applyConfigOptionRPC(t.Context(), request, rpc)
		return err
	}
	_, err = a.applyConfigOptionStandard(t.Context(), request)
	return err
}

func methodNotFound() error {
	return &acp.RequestError{Code: -32601, Message: "Method not found"}
}

// @covers AC-AGENTS-GROK-002.2
func TestGrokAdvertisedModelSuppressesSynthesizedEffort(t *testing.T) {
	a := typedGrokAdapter(t, typedModel(grokTypedModelA))
	if got := optionIDs(a.availableConfigOptions); !slices.Equal(got, []string{"model"}) {
		t.Fatalf("options = %v, want only the advertised model", got)
	}

	conn := &typedGrokConn{response: []acp.SessionConfigOption{typedModel(grokTypedModelA)}}
	if err := setTypedOption(t, a, conn, configOptionIDReasoningEffort, "high"); err != nil {
		t.Fatal(err)
	}
	if len(conn.legacyReqs) != 0 || len(conn.configReqs) != 1 {
		t.Fatalf("unadvertised effort must not use set_model: config=%d legacy=%d",
			len(conn.configReqs), len(conn.legacyReqs))
	}
}

// @covers AC-AGENTS-GROK-002.2
func TestGrokAdvertisedModelSwitchReplacesDependentOptions(t *testing.T) {
	a := typedGrokAdapter(t,
		typedModel(grokTypedModelA), typedEffort("high"),
		typedSelect(grokFastID, "", "on", "off", "on"),
	)
	conn := &typedGrokConn{response: []acp.SessionConfigOption{typedModel(grokTypedModelB)}}

	if err := a.setModelWithConn(t.Context(), conn, a.sessionID, grokTypedModelB); err != nil {
		t.Fatal(err)
	}

	if len(conn.legacyReqs) != 0 || len(conn.configReqs) != 1 {
		t.Fatalf("config=%d legacy=%d, want one set_config_option", len(conn.configReqs), len(conn.legacyReqs))
	}
	if got := optionIDs(a.availableConfigOptions); !slices.Equal(got, []string{"model"}) {
		t.Fatalf("options = %v, want dropped effort and fast", got)
	}
}

func TestGrokAdvertisedOptionsUseSetConfigOption(t *testing.T) {
	for configID, value := range map[string]string{
		configOptionIDReasoningEffort: "high", grokFastID: "on", "model": grokTypedModelB,
	} {
		t.Run(configID, func(t *testing.T) {
			options := []acp.SessionConfigOption{
				typedModel(grokTypedModelA), typedEffort("low"),
				typedSelect(grokFastID, "", "off", "off", "on"),
			}
			a := typedGrokAdapter(t, options...)
			conn := &typedGrokConn{response: options}
			if err := setTypedOption(t, a, conn, configID, value); err != nil {
				t.Fatal(err)
			}
			if len(conn.legacyReqs) != 0 || len(conn.configReqs) != 1 {
				t.Fatalf("config=%d legacy=%d", len(conn.configReqs), len(conn.legacyReqs))
			}
		})
	}
}

func TestGrokMethodNotFoundFallsBackToSetModel(t *testing.T) {
	for _, tc := range []struct{ name, configID, value, model, effort string }{
		{"model", "model", grokTypedModelB, grokTypedModelB, "high"},
		{"effort", configOptionIDReasoningEffort, "low", grokTypedModelA, "low"},
		{"set model", "", grokTypedModelB, grokTypedModelB, "high"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := typedGrokAdapter(t, typedModel(grokTypedModelA), typedEffort("high"))
			conn := &typedGrokConn{configErr: methodNotFound()}
			var err error
			if tc.configID == "" {
				err = a.setModelWithConn(t.Context(), conn, a.sessionID, tc.value)
			} else {
				err = setTypedOption(t, a, conn, tc.configID, tc.value)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(conn.legacyReqs) != 1 {
				t.Fatalf("legacy calls = %d, want 1", len(conn.legacyReqs))
			}
			request := conn.legacyReqs[0]
			if request.ModelId != tc.model || request.Meta[grokReasoningEffortMetaKey] != tc.effort {
				t.Fatalf("legacy request = %q %v", request.ModelId, request.Meta)
			}
			if got := currentGrokEffortFromConfig(a.availableConfigOptions); got != tc.effort {
				t.Fatalf("cached effort = %q, want %q", got, tc.effort)
			}
		})
	}
}

func TestGrokRejectedAdvertisedChangeNeverFallsBack(t *testing.T) {
	incompatible := &acp.RequestError{
		Code: -32600, Message: "Cannot switch model harness after first turn",
		Data: map[string]any{"code": "MODEL_SWITCH_INCOMPATIBLE_AGENT"},
	}
	for _, tc := range []struct {
		name, configID, value, want string
		err                         error
	}{
		{"invalid value", configOptionIDReasoningEffort, "low", "Invalid params",
			&acp.RequestError{Code: -32602, Message: "Invalid params"}},
		{"auth", "model", grokTypedModelB, "Authentication required",
			&acp.RequestError{Code: -32000, Message: "Authentication required"}},
		{"incompatible", "model", grokTypedModelB, "Start a new session", incompatible},
		{"incompatible set model", "", grokTypedModelB, "Start a new session", incompatible},
		{"fast is never emulated", grokFastID, "on", "Method not found", methodNotFound()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := typedGrokAdapter(t,
				typedModel(grokTypedModelA), typedEffort("high"),
				typedSelect(grokFastID, "", "off", "off", "on"),
			)
			before := cloneConfigOptions(a.availableConfigOptions)
			conn := &typedGrokConn{configErr: tc.err}
			var err error
			if tc.configID == "" {
				err = a.setModelWithConn(t.Context(), conn, a.sessionID, tc.value)
			} else {
				err = setTypedOption(t, a, conn, tc.configID, tc.value)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			var requestErr *acp.RequestError
			if !errors.As(err, &requestErr) {
				t.Fatalf("error lost its cause: %v", err)
			}
			if len(conn.legacyReqs) != 0 {
				t.Fatalf("legacy calls = %d, want 0", len(conn.legacyReqs))
			}
			if got := currentModelFromConfig(a.availableConfigOptions); got != currentModelFromConfig(before) {
				t.Fatalf("model changed after rejection: %q", got)
			}
		})
	}
}
