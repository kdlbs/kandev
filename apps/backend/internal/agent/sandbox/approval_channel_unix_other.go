//go:build !linux

package sandbox

import "context"

func (*ApprovalChannels) openUnixApprovalListener(context.Context, approvalChannelKey, string) (*approvalListener, error) {
	return nil, ErrConflict
}
