package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
)

type SourceIssueProviderContext = pluginv1.SourceIssueProviderContext
type SourceIssueProviderTransition = pluginv1.SourceIssueTransition

// SourceIssueProviderPlugin is an optional all-or-nothing extension for
// plugins that own source-issue providers. The Host dispatches neither method
// unless both are implemented.
type SourceIssueProviderPlugin interface {
	GetSourceIssueProviderCapabilities(context.Context, *SourceIssueProviderCapabilitiesRequest) (*SourceIssueProviderCapabilitiesResponse, error)
	ApplySourceIssueProviderWriteback(context.Context, *SourceIssueProviderWritebackRequest) (*SourceIssueProviderWritebackResponse, error)
}

type SourceIssueProviderCapabilitiesRequest = pluginv1.SourceIssueProviderCapabilitiesRequest
type SourceIssueProviderCapabilitiesResponse = pluginv1.SourceIssueProviderCapabilitiesResponse
type SourceIssueProviderWritebackRequest = pluginv1.SourceIssueProviderWritebackRequest
type SourceIssueProviderWritebackResponse = pluginv1.SourceIssueProviderWritebackResponse

func (r *RemotePlugin) GetSourceIssueProviderCapabilities(ctx context.Context, req *SourceIssueProviderCapabilitiesRequest) (*SourceIssueProviderCapabilitiesResponse, error) {
	return r.client.GetSourceIssueProviderCapabilities(ctx, req)
}

func (r *RemotePlugin) ApplySourceIssueProviderWriteback(ctx context.Context, req *SourceIssueProviderWritebackRequest) (*SourceIssueProviderWritebackResponse, error) {
	return r.client.ApplySourceIssueProviderWriteback(ctx, req)
}

var _ SourceIssueProviderPlugin = (*RemotePlugin)(nil)

func (s *grpcPluginServer) GetSourceIssueProviderCapabilities(ctx context.Context, req *pluginv1.SourceIssueProviderCapabilitiesRequest) (*pluginv1.SourceIssueProviderCapabilitiesResponse, error) {
	handler, ok := s.impl.(SourceIssueProviderPlugin)
	if !ok {
		return nil, unsupportedPluginExtension("source issue provider")
	}
	ctx = withPluginCallReference(ctx)
	return handler.GetSourceIssueProviderCapabilities(ctx, req)
}

func (s *grpcPluginServer) ApplySourceIssueProviderWriteback(ctx context.Context, req *pluginv1.SourceIssueProviderWritebackRequest) (*pluginv1.SourceIssueProviderWritebackResponse, error) {
	handler, ok := s.impl.(SourceIssueProviderPlugin)
	if !ok {
		return nil, unsupportedPluginExtension("source issue provider")
	}
	ctx = withPluginCallReference(ctx)
	return handler.ApplySourceIssueProviderWriteback(ctx, req)
}
