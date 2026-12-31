package pluginsdk

import (
	"bytes"
	"context"
	"errors"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type grpcUsageOwnershipClient struct {
	client pluginv1.HostClient
}

func (h *grpcHostClient) UsageOwnership() UsageOwnershipAPI {
	return grpcUsageOwnershipClient{client: h.client}
}

func (c grpcUsageOwnershipClient) Capabilities(ctx context.Context) (UsageOwnershipCapabilitiesV1, error) {
	response, err := c.client.GetUsageOwnershipCapabilitiesV1(ctx, &pluginv1.GetUsageOwnershipCapabilitiesV1Request{SchemaVersion: UsageOwnershipSchemaVersionV1})
	if err != nil {
		return UsageOwnershipCapabilitiesV1{}, err
	}
	if response.GetSupportedSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return UsageOwnershipCapabilitiesV1{}, status.Error(codes.Unimplemented, "usage ownership capability schema is unsupported")
	}
	return usageOwnershipCapabilitiesV1FromProto(response), nil
}

func (c grpcUsageOwnershipClient) BeginGeneration(ctx context.Context, request UsageOwnershipGenerationBeginRequestV1) (UsageOwnershipGenerationV1, error) {
	if err := request.validate(); err != nil {
		return UsageOwnershipGenerationV1{}, err
	}
	response, err := c.client.BeginUsageOwnershipGenerationV1(ctx, request.toProto())
	if err != nil {
		return UsageOwnershipGenerationV1{}, err
	}
	result := usageOwnershipGenerationV1FromProto(response)
	if err := validateUsageOwnershipStatusVersion(result.Status, result.SupportedSchemaVersion); err != nil {
		return UsageOwnershipGenerationV1{}, err
	}
	if err := validateUsageOwnershipGenerationResult(result); err != nil {
		return UsageOwnershipGenerationV1{}, err
	}
	return result, nil
}

func (c grpcUsageOwnershipClient) StageManifestPage(ctx context.Context, page UsageOwnershipManifestPageV1) (UsageOwnershipManifestPageResultV1, error) {
	request, err := page.requestProto()
	if err != nil {
		return UsageOwnershipManifestPageResultV1{}, err
	}
	response, err := c.client.StageUsageOwnershipManifestV1(ctx, request)
	if err != nil {
		return UsageOwnershipManifestPageResultV1{}, err
	}
	result := UsageOwnershipManifestPageResultV1{
		Status: response.GetStatus(), SupportedSchemaVersion: response.GetSupportedSchemaVersion(), AcceptedPageIndex: response.GetAcceptedPageIndex(),
	}
	if err := validateUsageOwnershipStatusVersion(result.Status, result.SupportedSchemaVersion); err != nil {
		return UsageOwnershipManifestPageResultV1{}, err
	}
	if result.Status == UsageOwnershipStatusAcceptedV1 && result.AcceptedPageIndex != page.PageIndex {
		return UsageOwnershipManifestPageResultV1{}, errors.New("Host acknowledged a different usage ownership manifest page")
	}
	return result, nil
}

func (c grpcUsageOwnershipClient) StageClaimChunk(ctx context.Context, chunk UsageOwnershipClaimChunkV1) (UsageOwnershipClaimChunkResultV1, error) {
	request, err := chunk.requestProto()
	if err != nil {
		return UsageOwnershipClaimChunkResultV1{}, err
	}
	response, err := c.client.StageUsageOwnershipClaimsV1(ctx, request)
	if err != nil {
		return UsageOwnershipClaimChunkResultV1{}, err
	}
	result := UsageOwnershipClaimChunkResultV1{
		Status: response.GetStatus(), SupportedSchemaVersion: response.GetSupportedSchemaVersion(),
		SourceHandle: cloneUsageOwnershipBytes(response.GetSourceHandle()), SubjectBinding: response.GetSubjectBinding(),
		AcceptedChunkIndex: response.GetAcceptedChunkIndex(),
	}
	if err := validateUsageOwnershipStatusVersion(result.Status, result.SupportedSchemaVersion); err != nil {
		return UsageOwnershipClaimChunkResultV1{}, err
	}
	if result.Status == UsageOwnershipStatusAcceptedV1 && (result.AcceptedChunkIndex != chunk.ChunkIndex || string(result.SourceHandle) != string(chunk.SourceHandle) || result.SubjectBinding != chunk.SubjectBinding) {
		return UsageOwnershipClaimChunkResultV1{}, errors.New("Host acknowledged a different usage ownership claim chunk")
	}
	return result, nil
}

func (c grpcUsageOwnershipClient) SealGeneration(ctx context.Context, request UsageOwnershipSealRequestV1) (UsageOwnershipSealResultV1, error) {
	if err := validateUsageOwnershipSealRequest(request); err != nil {
		return UsageOwnershipSealResultV1{}, err
	}
	response, err := c.client.SealUsageOwnershipGenerationV1(ctx, request.toProto())
	if err != nil {
		return UsageOwnershipSealResultV1{}, err
	}
	result := UsageOwnershipSealResultV1{
		Status: response.GetStatus(), SupportedSchemaVersion: response.GetSupportedSchemaVersion(),
		Receipt: usageOwnershipGenerationReceiptV1FromProto(response.GetReceipt()),
	}
	if err := validateUsageOwnershipStatusVersion(result.Status, result.SupportedSchemaVersion); err != nil {
		return UsageOwnershipSealResultV1{}, err
	}
	if err := validateUsageOwnershipSealResult(result, request); err != nil {
		return UsageOwnershipSealResultV1{}, err
	}
	return result, nil
}

func validateUsageOwnershipSealResult(result UsageOwnershipSealResultV1, request UsageOwnershipSealRequestV1) error {
	if err := validateUsageOwnershipSealReceipt(result.Status, result.Receipt, request); err != nil {
		return err
	}
	if result.Status == UsageOwnershipStatusCommittedV1 && result.Receipt.State != UsageOwnershipReceiptStateCommittedV1 {
		return errors.New("Host reported a committed generation without a committed receipt")
	}
	if result.Status == UsageOwnershipStatusSealedV1 && result.Receipt != nil && !isValidSealedUsageOwnershipReceiptState(result.Receipt.State) {
		return errors.New("Host returned an invalid state for a sealed usage ownership generation")
	}
	return nil
}

func validateUsageOwnershipSealReceipt(status string, receipt *UsageOwnershipGenerationReceiptV1, request UsageOwnershipSealRequestV1) error {
	if receipt == nil {
		if status == UsageOwnershipStatusSealedV1 || status == UsageOwnershipStatusCommittedV1 {
			return errors.New("Host sealed usage ownership without returning a receipt")
		}
		return nil
	}
	if err := validateUsageOwnershipReceipt(receipt); err != nil {
		return err
	}
	if receipt.GenerationID != request.GenerationID || !bytes.Equal(receipt.ManifestDigest, request.ManifestDigest) {
		return errors.New("Host returned a receipt for a different usage ownership generation")
	}
	return nil
}
func isValidSealedUsageOwnershipReceiptState(state string) bool {
	return state == UsageOwnershipReceiptStateSealedV1 || state == UsageOwnershipReceiptStatePendingV1 || state == UsageOwnershipReceiptStateCommittedV1
}

func (c grpcUsageOwnershipClient) GetGenerationReceipt(ctx context.Context, generationID string) (UsageOwnershipReceiptResultV1, error) {
	if err := validateUsageOwnershipGenerationID(generationID); err != nil {
		return UsageOwnershipReceiptResultV1{}, err
	}
	response, err := c.client.GetUsageOwnershipGenerationReceiptV1(ctx, &pluginv1.GetUsageOwnershipGenerationReceiptV1Request{
		SchemaVersion: UsageOwnershipSchemaVersionV1, GenerationId: generationID,
	})
	if err != nil {
		return UsageOwnershipReceiptResultV1{}, err
	}
	result := UsageOwnershipReceiptResultV1{
		Status: response.GetStatus(), SupportedSchemaVersion: response.GetSupportedSchemaVersion(),
		Receipt: usageOwnershipGenerationReceiptV1FromProto(response.GetReceipt()),
	}
	if err := validateUsageOwnershipStatusVersion(result.Status, result.SupportedSchemaVersion); err != nil {
		return UsageOwnershipReceiptResultV1{}, err
	}
	if result.Status == UsageOwnershipStatusFoundV1 {
		if err := validateUsageOwnershipReceipt(result.Receipt); err != nil {
			return UsageOwnershipReceiptResultV1{}, err
		}
		if result.Receipt == nil || result.Receipt.GenerationID != generationID {
			return UsageOwnershipReceiptResultV1{}, errors.New("Host returned a mismatched usage ownership receipt")
		}
	} else if result.Receipt != nil {
		return UsageOwnershipReceiptResultV1{}, errors.New("Host returned a usage ownership receipt without acknowledging it")
	}
	return result, nil
}

func (c grpcUsageOwnershipClient) AbortGeneration(ctx context.Context, generationID string) (UsageOwnershipAbortResultV1, error) {
	if err := validateUsageOwnershipGenerationID(generationID); err != nil {
		return UsageOwnershipAbortResultV1{}, err
	}
	response, err := c.client.AbortUsageOwnershipGenerationV1(ctx, &pluginv1.AbortUsageOwnershipGenerationV1Request{
		SchemaVersion: UsageOwnershipSchemaVersionV1, GenerationId: generationID,
	})
	if err != nil {
		return UsageOwnershipAbortResultV1{}, err
	}
	result := UsageOwnershipAbortResultV1{Status: response.GetStatus(), SupportedSchemaVersion: response.GetSupportedSchemaVersion()}
	if err := validateUsageOwnershipStatusVersion(result.Status, result.SupportedSchemaVersion); err != nil {
		return UsageOwnershipAbortResultV1{}, err
	}
	if !isKnownUsageOwnershipAbortStatus(result.Status) {
		return UsageOwnershipAbortResultV1{}, errors.New("Host returned an unknown usage ownership abort status")
	}
	return result, nil
}

func isKnownUsageOwnershipAbortStatus(status string) bool {
	switch status {
	case UsageOwnershipStatusAbortedV1, UsageOwnershipStatusAlreadyAbortedV1, UsageOwnershipStatusSealedV1,
		UsageOwnershipStatusCommittedV1, UsageOwnershipStatusUnsupportedVersionV1, UsageOwnershipStatusNotFoundV1:
		return true
	default:
		return false
	}
}

func (s *grpcHostServer) usageOwnershipAPI() (UsageOwnershipAPI, error) {
	api, ok := HostUsageOwnership(s.impl)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "versioned usage ownership is not supported")
	}
	return api, nil
}

func (s *grpcHostServer) GetUsageOwnershipCapabilitiesV1(ctx context.Context, request *pluginv1.GetUsageOwnershipCapabilitiesV1Request) (*pluginv1.GetUsageOwnershipCapabilitiesV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership capability request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return nil, status.Error(codes.InvalidArgument, "usage ownership capability schema version is unsupported")
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	capability, ok := api.(UsageOwnershipCapabilityAPI)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "usage ownership capabilities are not supported")
	}
	result, err := capability.Capabilities(ctx)
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

func (s *grpcHostServer) BeginUsageOwnershipGenerationV1(ctx context.Context, request *pluginv1.BeginUsageOwnershipGenerationV1Request) (*pluginv1.BeginUsageOwnershipGenerationV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership generation request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return &pluginv1.BeginUsageOwnershipGenerationV1Response{
			Status: UsageOwnershipStatusUnsupportedVersionV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		}, nil
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	domainRequest := usageOwnershipGenerationBeginRequestV1FromProto(request)
	if err := domainRequest.validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	result, err := api.BeginGeneration(ctx, domainRequest)
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

func (s *grpcHostServer) StageUsageOwnershipManifestV1(ctx context.Context, request *pluginv1.StageUsageOwnershipManifestV1Request) (*pluginv1.StageUsageOwnershipManifestV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership manifest request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return &pluginv1.StageUsageOwnershipManifestV1Response{
			Status: UsageOwnershipStatusUnsupportedVersionV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		}, nil
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	page := usageOwnershipManifestPageV1FromProto(request)
	if err := validateUsageOwnershipManifestRequest(request, page); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	result, err := api.StageManifestPage(ctx, page)
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

func (s *grpcHostServer) StageUsageOwnershipClaimsV1(ctx context.Context, request *pluginv1.StageUsageOwnershipClaimsV1Request) (*pluginv1.StageUsageOwnershipClaimsV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership claims request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return &pluginv1.StageUsageOwnershipClaimsV1Response{
			Status: UsageOwnershipStatusUnsupportedVersionV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		}, nil
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	chunk := usageOwnershipClaimChunkV1FromProto(request)
	if err := validateUsageOwnershipClaimRequest(request, chunk); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	result, err := api.StageClaimChunk(ctx, chunk)
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

func (s *grpcHostServer) SealUsageOwnershipGenerationV1(ctx context.Context, request *pluginv1.SealUsageOwnershipGenerationV1Request) (*pluginv1.SealUsageOwnershipGenerationV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership seal request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return &pluginv1.SealUsageOwnershipGenerationV1Response{
			Status: UsageOwnershipStatusUnsupportedVersionV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		}, nil
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	domainRequest := usageOwnershipSealRequestV1FromProto(request)
	if err := validateUsageOwnershipSealRequest(domainRequest); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	result, err := api.SealGeneration(ctx, domainRequest)
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

func (s *grpcHostServer) GetUsageOwnershipGenerationReceiptV1(ctx context.Context, request *pluginv1.GetUsageOwnershipGenerationReceiptV1Request) (*pluginv1.GetUsageOwnershipGenerationReceiptV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership receipt request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return &pluginv1.GetUsageOwnershipGenerationReceiptV1Response{
			Status: UsageOwnershipStatusUnsupportedVersionV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		}, nil
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	result, err := api.GetGenerationReceipt(ctx, request.GetGenerationId())
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

func (s *grpcHostServer) AbortUsageOwnershipGenerationV1(ctx context.Context, request *pluginv1.AbortUsageOwnershipGenerationV1Request) (*pluginv1.AbortUsageOwnershipGenerationV1Response, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "usage ownership abort request is required")
	}
	if request.GetSchemaVersion() != UsageOwnershipSchemaVersionV1 {
		return &pluginv1.AbortUsageOwnershipGenerationV1Response{
			Status: UsageOwnershipStatusUnsupportedVersionV1, SupportedSchemaVersion: UsageOwnershipSchemaVersionV1,
		}, nil
	}
	api, err := s.usageOwnershipAPI()
	if err != nil {
		return nil, err
	}
	result, err := api.AbortGeneration(ctx, request.GetGenerationId())
	if err != nil {
		return nil, err
	}
	return result.toProto(), nil
}

var _ UsageOwnershipAPI = grpcUsageOwnershipClient{}
var _ UsageOwnershipCapabilityAPI = grpcUsageOwnershipClient{}
var _ UsageOwnershipHost = (*grpcHostClient)(nil)
var _ pluginv1.HostServer = (*grpcHostServer)(nil)
