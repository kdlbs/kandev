package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *grpcHostServer) sessionTurnReader() (SessionTurnReader, error) {
	if s.sessionTurns == nil || s.sessionTurns.SessionTurns() == nil {
		return nil, status.Error(codes.Unimplemented, "session turn timing reads are unavailable")
	}
	return s.sessionTurns.SessionTurns(), nil
}

func (s *grpcHostServer) ListSessionTurnsExact(
	ctx context.Context,
	request *pluginv1.ListSessionTurnsExactRequest,
) (*pluginv1.ListSessionTurnsExactResponse, error) {
	reader, err := s.sessionTurnReader()
	if err != nil {
		return nil, err
	}
	page, err := reader.ListSessionTurns(ctx, SessionTurnQuery{
		RequestID: request.GetRequestId(), WorkspaceID: request.GetWorkspaceId(),
		TaskID: request.GetTaskId(), SessionID: request.GetSessionId(),
		StartedFrom: request.StartedFrom, StartedBefore: request.StartedBefore,
		Page: exactReadPageFromProto(request.GetPage()),
	})
	if err != nil {
		return nil, err
	}
	items := make([]*pluginv1.SessionTurnObservation, len(page.Items))
	for i, item := range page.Items {
		items[i] = sessionTurnObservationToProto(item)
	}
	return &pluginv1.ListSessionTurnsExactResponse{
		Items: items, PageInfo: exactReadPageInfoToProto(page.PageInfo),
	}, nil
}
