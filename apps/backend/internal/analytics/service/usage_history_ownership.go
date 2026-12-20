package service

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/analytics/repository"
	"github.com/kdlbs/kandev/pluginsdk"
)

var (
	errUsageOwnershipPublisherUnavailable = errors.New("usage ownership publisher is unavailable")
	errUsageOwnershipPublicationPending   = errors.New("usage ownership publication did not commit")
)

func (s *Service) ownershipRepository() (repository.UsageOwnershipRepository, error) {
	repo, ok := s.repo.(repository.UsageOwnershipRepository)
	if !ok || repo == nil {
		return nil, errors.New("usage ownership staging is unavailable")
	}
	return repo, nil
}

func (s *Service) BeginUsageOwnershipGeneration(ctx context.Context, collector string, request pluginsdk.UsageOwnershipGenerationBeginRequestV1) (pluginsdk.UsageOwnershipGenerationV1, error) {
	repo, err := s.ownershipRepository()
	if err != nil {
		return pluginsdk.UsageOwnershipGenerationV1{}, err
	}
	return repo.BeginUsageOwnershipGeneration(ctx, collector, request)
}

func (s *Service) StageUsageOwnershipManifestPage(ctx context.Context, collector string, page pluginsdk.UsageOwnershipManifestPageV1) (pluginsdk.UsageOwnershipManifestPageResultV1, error) {
	repo, err := s.ownershipRepository()
	if err != nil {
		return pluginsdk.UsageOwnershipManifestPageResultV1{}, err
	}
	return repo.StageUsageOwnershipManifestPage(ctx, collector, page)
}

func (s *Service) StageUsageOwnershipClaimChunk(ctx context.Context, collector string, chunk pluginsdk.UsageOwnershipClaimChunkV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	repo, err := s.ownershipRepository()
	if err != nil {
		return pluginsdk.UsageOwnershipClaimChunkResultV1{}, err
	}
	return repo.StageUsageOwnershipClaimChunk(ctx, collector, chunk)
}

func (s *Service) SealUsageOwnershipGeneration(ctx context.Context, collector string, request pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	repo, err := s.ownershipRepository()
	if err != nil {
		return pluginsdk.UsageOwnershipSealResultV1{}, err
	}
	result, err := repo.SealUsageOwnershipGeneration(ctx, collector, request)
	if err != nil || result.Status != pluginsdk.UsageOwnershipStatusSealedV1 || result.Receipt == nil {
		return result, err
	}
	publisher, ok := s.repo.(repository.UsageOwnershipPublisher)
	if !ok || publisher == nil {
		return result, errUsageOwnershipPublisherUnavailable
	}
	receipt, publishErr := publisher.PublishUsageOwnershipGeneration(ctx, collector, request.GenerationID)
	if publishErr != nil {
		return result, publishErr
	}
	if receipt.State != pluginsdk.UsageOwnershipReceiptStateCommittedV1 || receipt.GenerationID != request.GenerationID ||
		receipt.ReceiptID == "" || receipt.ReceiptID != result.Receipt.ReceiptID ||
		receipt.PublishedScopeGeneration == nil || *receipt.PublishedScopeGeneration <= 0 {
		return result, errUsageOwnershipPublicationPending
	}
	result.Receipt = &receipt
	result.Status = pluginsdk.UsageOwnershipStatusCommittedV1
	return result, nil
}

func (s *Service) GetUsageOwnershipGenerationReceipt(ctx context.Context, collector, generationID string) (pluginsdk.UsageOwnershipReceiptResultV1, error) {
	repo, err := s.ownershipRepository()
	if err != nil {
		return pluginsdk.UsageOwnershipReceiptResultV1{}, err
	}
	return repo.GetUsageOwnershipGenerationReceipt(ctx, collector, generationID)
}

func (s *Service) AbortUsageOwnershipGeneration(ctx context.Context, collector, generationID string) (pluginsdk.UsageOwnershipAbortResultV1, error) {
	repo, err := s.ownershipRepository()
	if err != nil {
		return pluginsdk.UsageOwnershipAbortResultV1{}, err
	}
	return repo.AbortUsageOwnershipGeneration(ctx, collector, generationID)
}
