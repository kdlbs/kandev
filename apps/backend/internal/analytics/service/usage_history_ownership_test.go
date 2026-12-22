package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/analytics/repository"
	"github.com/kdlbs/kandev/pluginsdk"
)

type ownershipServiceRepositoryStub struct {
	*ownershipStagingRepositoryStub
	publisher repository.UsageOwnershipPublisher
}

type ownershipStagingRepositoryStub struct {
	repository.Repository
	repository.UsageOwnershipRepository
	seal pluginsdk.UsageOwnershipSealResultV1
}

func (r *ownershipStagingRepositoryStub) SealUsageOwnershipGeneration(context.Context, string, pluginsdk.UsageOwnershipSealRequestV1) (pluginsdk.UsageOwnershipSealResultV1, error) {
	return r.seal, nil
}

func (r *ownershipServiceRepositoryStub) PublishUsageOwnershipGeneration(ctx context.Context, collector, generationID string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	if r.publisher == nil {
		return pluginsdk.UsageOwnershipGenerationReceiptV1{}, errors.New("publisher stub is unavailable")
	}
	return r.publisher.PublishUsageOwnershipGeneration(ctx, collector, generationID)
}

type ownershipPublisherStub struct {
	receipt pluginsdk.UsageOwnershipGenerationReceiptV1
	err     error
}

func (p ownershipPublisherStub) PublishUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error) {
	return p.receipt, p.err
}

func TestSealUsageOwnershipGenerationReturnsPublicationError(t *testing.T) {
	wantErr := errors.New("publisher unavailable")
	repo := &ownershipServiceRepositoryStub{
		ownershipStagingRepositoryStub: &ownershipStagingRepositoryStub{seal: pluginsdk.UsageOwnershipSealResultV1{
			Status: pluginsdk.UsageOwnershipStatusSealedV1,
			Receipt: &pluginsdk.UsageOwnershipGenerationReceiptV1{
				GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateSealedV1,
			},
		}},
		publisher: ownershipPublisherStub{err: wantErr},
	}

	result, err := New(repo).SealUsageOwnershipGeneration(context.Background(), "collector", pluginsdk.UsageOwnershipSealRequestV1{GenerationID: "generation"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected publication error %v to propagate, got %v", wantErr, err)
	}
	if result.Status != pluginsdk.UsageOwnershipStatusSealedV1 || result.Receipt == nil || result.Receipt.State != pluginsdk.UsageOwnershipReceiptStateSealedV1 {
		t.Fatalf("expected durable sealed receipt to remain visible with the error, got %+v", result)
	}
}

func TestSealUsageOwnershipGenerationRequiresCommittedReceipt(t *testing.T) {
	scopeGeneration := int64(1)
	sealed := pluginsdk.UsageOwnershipSealResultV1{
		Status: pluginsdk.UsageOwnershipStatusSealedV1,
		Receipt: &pluginsdk.UsageOwnershipGenerationReceiptV1{
			GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateSealedV1,
		},
	}
	tests := []struct {
		name    string
		receipt pluginsdk.UsageOwnershipGenerationReceiptV1
	}{
		{
			name: "sealed receipt",
			receipt: pluginsdk.UsageOwnershipGenerationReceiptV1{
				GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateSealedV1,
				PublishedScopeGeneration: &scopeGeneration,
			},
		},
		{
			name: "different generation",
			receipt: pluginsdk.UsageOwnershipGenerationReceiptV1{
				GenerationID: "other-generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateCommittedV1,
				PublishedScopeGeneration: &scopeGeneration,
			},
		},
		{
			name: "different receipt",
			receipt: pluginsdk.UsageOwnershipGenerationReceiptV1{
				GenerationID: "generation", ReceiptID: "other-receipt", State: pluginsdk.UsageOwnershipReceiptStateCommittedV1,
				PublishedScopeGeneration: &scopeGeneration,
			},
		},
		{
			name: "missing published scope generation",
			receipt: pluginsdk.UsageOwnershipGenerationReceiptV1{
				GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateCommittedV1,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &ownershipServiceRepositoryStub{
				ownershipStagingRepositoryStub: &ownershipStagingRepositoryStub{seal: sealed},
				publisher:                      ownershipPublisherStub{receipt: test.receipt},
			}
			_, err := New(repo).SealUsageOwnershipGeneration(context.Background(), "collector", pluginsdk.UsageOwnershipSealRequestV1{GenerationID: "generation"})
			if err == nil {
				t.Fatal("expected invalid publisher receipt to fail closed")
			}
		})
	}
}

func TestSealUsageOwnershipGenerationRequiresPublisher(t *testing.T) {
	repo := &ownershipStagingRepositoryStub{seal: pluginsdk.UsageOwnershipSealResultV1{
		Status: pluginsdk.UsageOwnershipStatusSealedV1,
		Receipt: &pluginsdk.UsageOwnershipGenerationReceiptV1{
			GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateSealedV1,
		},
	}}

	_, err := New(repo).SealUsageOwnershipGeneration(context.Background(), "collector", pluginsdk.UsageOwnershipSealRequestV1{GenerationID: "generation"})
	if err == nil {
		t.Fatal("expected missing publisher capability to fail closed")
	}
}

func TestSealUsageOwnershipGenerationReturnsCommittedReceipt(t *testing.T) {
	scopeGeneration := int64(1)
	receipt := pluginsdk.UsageOwnershipGenerationReceiptV1{
		GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateCommittedV1,
		PublishedScopeGeneration: &scopeGeneration,
	}
	repo := &ownershipServiceRepositoryStub{
		ownershipStagingRepositoryStub: &ownershipStagingRepositoryStub{seal: pluginsdk.UsageOwnershipSealResultV1{
			Status: pluginsdk.UsageOwnershipStatusSealedV1,
			Receipt: &pluginsdk.UsageOwnershipGenerationReceiptV1{
				GenerationID: "generation", ReceiptID: "receipt", State: pluginsdk.UsageOwnershipReceiptStateSealedV1,
			},
		}},
		publisher: ownershipPublisherStub{receipt: receipt},
	}

	result, err := New(repo).SealUsageOwnershipGeneration(context.Background(), "collector", pluginsdk.UsageOwnershipSealRequestV1{GenerationID: "generation"})
	if err != nil {
		t.Fatalf("expected committed publication, got %v", err)
	}
	if result.Status != pluginsdk.UsageOwnershipStatusCommittedV1 || result.Receipt == nil || result.Receipt.State != pluginsdk.UsageOwnershipReceiptStateCommittedV1 {
		t.Fatalf("expected committed result, got %+v", result)
	}
}
