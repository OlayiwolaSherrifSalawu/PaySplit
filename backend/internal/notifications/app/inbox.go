package app

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// NotificationView is one in-app notice.
type NotificationView struct {
	ID        uuid.UUID  `json:"id"`
	Event     string     `json:"event"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ReadAt    *time.Time `json:"readAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

// InboxView is the bell's panel: the newest 30 notices and how many of
// all of them are unread.
type InboxView struct {
	Unread int                `json:"unread"`
	Items  []NotificationView `json:"items"`
}

func (s *Service) Inbox(ctx context.Context, userID uuid.UUID) (InboxView, error) {
	items, unread, err := s.Store.Inbox(ctx, userID)
	if err != nil {
		return InboxView{}, err
	}
	return InboxView{Unread: unread, Items: items}, nil
}

// MarkAllRead marks every unread notice read; they stay in the list.
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	return s.Store.MarkAllRead(ctx, userID, s.Now())
}
