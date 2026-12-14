package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	settingscontroller "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/controller"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	externalprofiles "github.com/kdlbs/kandev/apps/backend/internal/externalagent/profiles"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestExternalProfileErrorsDoNotExposeNativeDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, observed := observer.New(zap.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	handler := &TaskHandlers{logger: log}

	cases := []struct {
		name       string
		err        error
		status     int
		code       string
		message    string
		logMessage string
	}{
		{
			name:   "provider validation",
			err:    fmt.Errorf("%w: model id %q is invalid", settingscontroller.ErrInvalidProviderConfig, "private-model-value"),
			status: http.StatusBadRequest, code: "profile_invalid", message: "profile change is invalid",
		},
		{
			name: "profile in use",
			err: &settingscontroller.ErrProfileInUseDetail{
				DynamicProfiles: []settingscontroller.DynamicProfileReference{{ID: "private-id", Name: "private configuration name"}},
			},
			status: http.StatusConflict, code: "profile_in_use", message: "profile is still in use",
		},
		{
			name:   "Office validation",
			err:    fmt.Errorf("%w: %q", externalprofiles.ErrOfficeProfileValidation, "private-office-value"),
			status: http.StatusBadRequest, code: "profile_invalid", message: "profile change is invalid",
		},
		{
			name:   "Office conflict",
			err:    fmt.Errorf("%w: %q", externalprofiles.ErrOfficeProfileConflict, "private-office-value"),
			status: http.StatusConflict, code: "profile_conflict", message: "profile cannot be changed in its current state",
		},
		{
			name:   "credential source conflict",
			err:    fmt.Errorf("%w: %q", models.ErrProfileCredentialSourcesChanged, "private-source-detail"),
			status: http.StatusConflict, code: "profile_conflict", message: "profile cannot be changed in its current state",
		},
		{
			name:   "internal failure",
			err:    errors.New("database failure containing private connection settings"),
			status: http.StatusInternalServerError, code: "internal_error", message: "internal error",
			logMessage: "external agent profile request failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			handler.writeExternalProfileError(ctx, tc.err)
			require.Equal(t, tc.status, recorder.Code)
			require.Contains(t, recorder.Body.String(), `"code":"`+tc.code+`"`)
			require.Contains(t, recorder.Body.String(), tc.message)
			require.NotContains(t, recorder.Body.String(), "private")
			if tc.logMessage != "" {
				entries := observed.FilterMessage(tc.logMessage).All()
				require.Len(t, entries, 1)
				require.NotContains(t, entries[0].ContextMap(), "error")
				require.NotContains(t, entries[0].ContextMap(), "private connection settings")
			}
		})
	}
}
