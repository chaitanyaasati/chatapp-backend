package repository

import (
	"context"

	"chatapp/internal/models"

	"github.com/jackc/pgx/v5"
)

// CreateMessage inserts a message and updates the group's denormalized
// last_message_at / last_message_preview columns, in a single transaction
// (feature #6 fast listing).
func (r *Repository) CreateMessage(ctx context.Context, m *models.Message) (*models.Message, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var out models.Message
	err = tx.QueryRow(ctx, `
		INSERT INTO messages (group_id, sender_id, type, content, image_url)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, group_id, sender_id, type, content, image_url, created_at`,
		m.GroupID, m.SenderID, m.Type, m.Content, m.ImageURL,
	).Scan(&out.ID, &out.GroupID, &out.SenderID, &out.Type, &out.Content, &out.ImageURL, &out.CreatedAt)
	if err != nil {
		return nil, err
	}

	preview := messagePreview(&out)
	if _, err = tx.Exec(ctx, `
		UPDATE groups
		SET last_message_at = $1, last_message_preview = $2
		WHERE id = $3`,
		out.CreatedAt, preview, out.GroupID,
	); err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListMessages returns a group's messages newest-first, paginated with an
// optional "before" timestamp cursor.
func (r *Repository) ListMessages(ctx context.Context, groupID string, limit int, before *string) ([]models.Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	var rows pgx.Rows
	var err error

	if before != nil && *before != "" {
		rows, err = r.pool.Query(ctx, `
			SELECT id, group_id, sender_id, type, content, image_url, created_at
			FROM messages
			WHERE group_id = $1 AND created_at < $2
			ORDER BY created_at DESC
			LIMIT $3`,
			groupID, *before, limit,
		)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, group_id, sender_id, type, content, image_url, created_at
			FROM messages
			WHERE group_id = $1
			ORDER BY created_at DESC
			LIMIT $2`,
			groupID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := make([]models.Message, 0)
	for rows.Next() {
		var m models.Message
		if err := rows.Scan(&m.ID, &m.GroupID, &m.SenderID, &m.Type, &m.Content, &m.ImageURL, &m.CreatedAt); err != nil {
			return nil, err
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

// messagePreview builds a short human-readable preview for the group list.
func messagePreview(m *models.Message) string {
	if m.Type == models.MessageTypeImage {
		return "📷 Image"
	}
	if m.Content == nil {
		return ""
	}
	s := *m.Content
	const max = 120
	if len(s) > max {
		return s[:max]
	}
	return s
}
