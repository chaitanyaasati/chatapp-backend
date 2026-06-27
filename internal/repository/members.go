package repository

import (
	"context"

	"chatapp/internal/models"
)

// IsMember reports whether the user belongs to the group.
func (r *Repository) IsMember(ctx context.Context, groupID, userID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = $1 AND user_id = $2)`,
		groupID, userID,
	).Scan(&exists)
	return exists, err
}

// AddMember adds a user to a group and increments member_count, in one
// transaction. If the user is already a member, it returns ErrAlreadyMember.
func (r *Repository) AddMember(ctx context.Context, groupID, userID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
		INSERT INTO group_members (group_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (group_id, user_id) DO NOTHING`,
		groupID, userID, models.RoleMember,
	)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrAlreadyMember
	}

	if _, err = tx.Exec(ctx, `
		UPDATE groups SET member_count = member_count + 1 WHERE id = $1`,
		groupID,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ErrAlreadyMember is returned when adding a user who is already in the group.
var ErrAlreadyMember = errAlreadyMember{}

type errAlreadyMember struct{}

func (errAlreadyMember) Error() string { return "user is already a member" }

// ListMembers returns all members of a group with their user details.
func (r *Repository) ListMembers(ctx context.Context, groupID string) ([]models.Member, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT gm.group_id, gm.user_id, u.username, u.email, gm.role, gm.joined_at
		FROM group_members gm
		JOIN users u ON u.id = gm.user_id
		WHERE gm.group_id = $1
		ORDER BY gm.joined_at`,
		groupID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make([]models.Member, 0)
	for rows.Next() {
		var m models.Member
		if err := rows.Scan(&m.GroupID, &m.UserID, &m.Username, &m.Email, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

// MemberIDs returns the user IDs of all members of a group (used for ws fan-out).
func (r *Repository) MemberIDs(ctx context.Context, groupID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT user_id FROM group_members WHERE group_id = $1`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GroupIDsForUser returns every group ID the user is a member of (used to
// subscribe a freshly-connected WebSocket client).
func (r *Repository) GroupIDsForUser(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT group_id FROM group_members WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
