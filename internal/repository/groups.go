package repository

import (
	"context"
	"errors"

	"chatapp/internal/models"

	"github.com/jackc/pgx/v5"
)

// CreateGroup creates a group and adds the creator as the owner member, in a
// single transaction. member_count starts at 1.
func (r *Repository) CreateGroup(ctx context.Context, name, ownerID string) (*models.Group, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var g models.Group
	err = tx.QueryRow(ctx, `
		INSERT INTO groups (name, owner_id, member_count)
		VALUES ($1, $2, 1)
		RETURNING id, name, owner_id, is_frozen, last_message_at, last_message_preview, member_count, created_at`,
		name, ownerID,
	).Scan(&g.ID, &g.Name, &g.OwnerID, &g.IsFrozen, &g.LastMessageAt, &g.LastMessagePreview, &g.MemberCount, &g.CreatedAt)
	if err != nil {
		return nil, err
	}

	if _, err = tx.Exec(ctx, `
		INSERT INTO group_members (group_id, user_id, role)
		VALUES ($1, $2, $3)`,
		g.ID, ownerID, models.RoleOwner,
	); err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &g, nil
}

// GetGroup returns a group by ID.
func (r *Repository) GetGroup(ctx context.Context, id string) (*models.Group, error) {
	var g models.Group
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, owner_id, is_frozen, last_message_at, last_message_preview, member_count, created_at
		FROM groups WHERE id = $1`,
		id,
	).Scan(&g.ID, &g.Name, &g.OwnerID, &g.IsFrozen, &g.LastMessageAt, &g.LastMessagePreview, &g.MemberCount, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// SetFrozen toggles a group's frozen state.
func (r *Repository) SetFrozen(ctx context.Context, groupID string, frozen bool) error {
	ct, err := r.pool.Exec(ctx, `UPDATE groups SET is_frozen = $1 WHERE id = $2`, frozen, groupID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListGroupsForUser returns every group the user belongs to, ordered by most
// recent activity, including the denormalized last-message fields (feature #6).
func (r *Repository) ListGroupsForUser(ctx context.Context, userID string) ([]models.Group, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT g.id, g.name, g.owner_id, g.is_frozen, g.last_message_at, g.last_message_preview, g.member_count, g.created_at
		FROM groups g
		JOIN group_members gm ON gm.group_id = g.id
		WHERE gm.user_id = $1
		ORDER BY COALESCE(g.last_message_at, g.created_at) DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := make([]models.Group, 0)
	for rows.Next() {
		var g models.Group
		if err := rows.Scan(&g.ID, &g.Name, &g.OwnerID, &g.IsFrozen, &g.LastMessageAt, &g.LastMessagePreview, &g.MemberCount, &g.CreatedAt); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}
