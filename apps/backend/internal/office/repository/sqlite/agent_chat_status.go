package sqlite

import "context"

type AgentChatStatus struct {
	Status  string `json:"status,omitempty"`
	ReplyID string `json:"reply_id,omitempty"`
}

// AgentChatStatuses reads only message IDs and delivery state for the sidebar.
func (r *Repository) AgentChatStatuses(ctx context.Context, workspaceID string) (map[string]AgentChatStatus, error) {
	var latest []struct {
		Agent   string `db:"agent_profile_id"`
		UserID  string `db:"user_id"`
		ReplyID string `db:"reply_id"`
	}
	const query = `SELECT a.agent_profile_id,
 COALESCE((SELECT c.id FROM task_comments c WHERE c.task_id=a.task_id AND c.author_type='user' ORDER BY c.created_at DESC,c.id DESC LIMIT 1),'') AS user_id,
 COALESCE((SELECT c.id FROM task_comments c WHERE c.task_id=a.task_id AND c.author_type='agent' ORDER BY c.created_at DESC,c.id DESC LIMIT 1),'') AS reply_id
 FROM office_agent_chats a WHERE a.workspace_id=?`
	if err := r.ro.SelectContext(ctx, &latest, r.ro.Rebind(query), workspaceID); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(latest))
	for _, chat := range latest {
		if chat.UserID != "" {
			ids = append(ids, chat.UserID)
		}
	}
	deliveries, err := r.AgentChatDelivery(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[string]AgentChatStatus, len(latest))
	for _, chat := range latest {
		d, ok := deliveries[chat.UserID]
		state := d.Status
		if state == "queued" && d.RetryAt != nil {
			state = "retrying"
		}
		if !ok && chat.UserID != "" {
			state = "undelivered"
		}
		result[chat.Agent] = AgentChatStatus{Status: state, ReplyID: chat.ReplyID}
	}
	return result, nil
}
