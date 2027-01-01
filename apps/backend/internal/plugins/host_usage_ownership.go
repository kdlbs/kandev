package plugins

import (
	"context"

	analyticsservice "github.com/kandev/kandev/internal/analytics/service"
	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type usageOwnershipSource interface {
	BeginUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error)
	StageUsageOwnershipManifestPage(context.Context, string, pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error)
	StageUsageOwnershipClaimChunk(context.Context, string, pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error)
	SealUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error)
	GetUsageOwnershipGenerationReceipt(context.Context, string, string) (pluginsdk.UsageOwnershipReceiptResultV1, error)
	AbortUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipAbortResultV1, error)
}

type retainedUsageOwnershipAPI struct{ host *pluginHost }

func (h *pluginHost) UsageOwnership() pluginsdk.UsageOwnershipAPI {
	return retainedUsageOwnershipAPI{host: h}
}

func (r retainedUsageOwnershipAPI) source() (usageOwnershipSource, error) {
	if r.host.usageDep == nil {
		return nil, status.Error(codes.Unimplemented, "versioned usage ownership is unsupported")
	}
	source, ok := r.host.usageDep().(usageOwnershipSource)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "versioned usage ownership is unsupported")
	}
	return source, nil
}

func (r retainedUsageOwnershipAPI) accessContext(ctx context.Context, workspace string) (context.Context, error) {
	if !r.host.capabilities.CanWrite(resourceSessionUsage) {
		return ctx, permissionDenied(apiWriteCapability(resourceSessionUsage))
	}
	return r.host.usageAccessContext(ctx, workspace)
}

func (r retainedUsageOwnershipAPI) BeginGeneration(ctx context.Context, request pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error) {
	ctx, err := r.accessContext(ctx, request.WorkspaceID)
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	source, err := r.source()
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	result, err := source.BeginUsageOwnershipGeneration(ctx, r.host.pluginID, request)
	return result, usagePublicError(err)
}

func (r retainedUsageOwnershipAPI) StageManifestPage(ctx context.Context, page pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error) {
	ctx, err := r.accessContext(ctx, "")
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	source, err := r.source()
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	result, err := source.StageUsageOwnershipManifestPage(ctx, r.host.pluginID, page)
	return result, usagePublicError(err)
}

func (r retainedUsageOwnershipAPI) StageClaimChunk(ctx context.Context, chunk pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	ctx, err := r.accessContext(ctx, "")
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	source, err := r.source()
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	result, err := source.StageUsageOwnershipClaimChunk(ctx, r.host.pluginID, chunk)
	return result, usagePublicError(err)
}

func (r retainedUsageOwnershipAPI) SealGeneration(ctx context.Context, request pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	ctx, err := r.accessContext(ctx, "")
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	source, err := r.source()
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	result, err := source.SealUsageOwnershipGeneration(ctx, r.host.pluginID, request)
	return result, usagePublicError(err)
}

func (r retainedUsageOwnershipAPI) GetGenerationReceipt(ctx context.Context, generationID string) (pluginsdk.UsageOwnershipReceiptResultV1, error) {
	ctx, err := r.accessContext(ctx, "")
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	source, err := r.source()
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	result, err := source.GetUsageOwnershipGenerationReceipt(ctx, r.host.pluginID, generationID)
	return result, usagePublicError(err)
}

func (r retainedUsageOwnershipAPI) AbortGeneration(ctx context.Context, generationID string) (pluginsdk.UsageOwnershipAbortResultV1, error) {
	ctx, err := r.accessContext(ctx, "")
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	source, err := r.source()
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	result, err := source.AbortUsageOwnershipGeneration(ctx, r.host.pluginID, generationID)
	return result, usagePublicError(err)
}

func (r retainedUsageOwnershipAPI) Capabilities(ctx context.Context) (pluginsdk.UsageOwnershipCapabilitiesV1, error) {
	if _, err := r.accessContext(ctx, ""); err != nil {
		return pluginsdk.UsageOwnershipCapabilitiesV1{}, err
	}
	if _, err := r.source(); err != nil {
		return pluginsdk.UsageOwnershipCapabilitiesV1{}, err
	}
	return pluginsdk.UsageOwnershipCapabilitiesV1{DeltaGenerations: true, ClaimOccurrenceTimes: true}, nil
}

var _ pluginsdk.UsageOwnershipHost = (*pluginHost)(nil)
var _ pluginsdk.UsageOwnershipCapabilityAPI = retainedUsageOwnershipAPI{}
var _ usageOwnershipSource = (*analyticsservice.Service)(nil)
