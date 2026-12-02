package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
)

const (
	uniqueViolation = "23505"
	usersTable      = "users"

	consumeInvitation = `UPDATE invitations SET consumed_at = $2, code_hash = NULL, proof_hash = NULL,
			staged_name = NULL, staged_job_title = NULL, staged_password_hash = NULL, staged_sealed_secret = NULL
		WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > $2`
	activateOrganization = `UPDATE organizations SET status = $2 WHERE id = $1 AND status = $3`
	insertAcceptedUser   = `INSERT INTO users
		(id, email, password_hash, sealed_second_factor_secret, last_accepted_second_factor_step)
		VALUES ($1, $2, $3, $4, $5)`
	insertMembership = `INSERT INTO memberships
		(id, user_id, organization_id, name, job_title, organization_role, status, created_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8)`
	insertAssignment = `INSERT INTO department_assignments (id, membership_id, department_id, role, created_at)
		VALUES ($1, $2, $3, $4, $5)`
	membershipActive = "active"
	openMembership   = "memberships_one_open_per_user_organization"
)

// AcceptInvitation consumes the Invitation, creates the User and Membership, activates the
// Organization, and stores the Audit Record in one transaction. It returns identity.ErrNotFound when
// the Invitation is not usable, directory.ErrOrganizationNotPending, or directory.ErrAccountExists.
func (s *Store) AcceptInvitation(ctx context.Context, acceptance directory.Acceptance) error {
	err := s.inScope(ctx, platformScope(), func(tx pgx.Tx) error {
		if err := consume(ctx, tx, acceptance); err != nil {
			return err
		}
		if err := insertAccepted(ctx, tx, acceptance); err != nil {
			return err
		}
		if err := place(ctx, tx, acceptance); err != nil {
			return err
		}
		record := acceptance.Record
		_, err := tx.Exec(ctx, insertAuditRecord, record.ID, string(record.Actor), string(record.Action),
			record.OrganizationID, record.OccurredAt)
		return err
	})
	return acceptanceFailure(err)
}

func acceptanceFailure(err error) error {
	var failure *pgconn.PgError
	if errors.As(err, &failure) && failure.Code == uniqueViolation && failure.TableName == usersTable {
		return directory.ErrAccountExists
	}
	if errors.As(err, &failure) && failure.Code == uniqueViolation && failure.ConstraintName == openMembership {
		return directory.ErrAlreadyMember
	}
	if err != nil {
		return fmt.Errorf("accept invitation: %w", err)
	}
	return nil
}

func consume(ctx context.Context, tx pgx.Tx, acceptance directory.Acceptance) error {
	tag, err := tx.Exec(ctx, consumeInvitation, string(acceptance.InvitationID), acceptance.AcceptedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return identity.ErrNotFound
	}
	return nil
}

func insertOrProveUser(ctx context.Context, tx pgx.Tx, user directory.NewUser) error {
	if !user.Existing {
		_, err := tx.Exec(ctx, insertAcceptedUser, string(user.ID), string(user.Email), user.PasswordHash,
			user.SealedSecret, user.LastSecondFactorStep)
		return err
	}
	if user.LastSecondFactorStep == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, acceptStep, string(user.ID), user.LastSecondFactorStep)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return directory.ErrAuthenticatorCodeInvalid
	}
	return nil
}

func place(ctx context.Context, tx pgx.Tx, acceptance directory.Acceptance) error {
	assignment := acceptance.Assignment
	if acceptance.Appointment {
		return requireActive(ctx, tx, acceptance.OrganizationID)
	}
	if assignment == nil {
		return activate(ctx, tx, acceptance.OrganizationID)
	}
	_, err := tx.Exec(ctx, insertAssignment, assignment.ID, string(acceptance.Membership.ID),
		string(assignment.Department), string(assignment.Role), acceptance.AcceptedAt)
	return err
}

func requireActive(ctx context.Context, tx pgx.Tx, id organizations.ID) error {
	var status string
	if err := tx.QueryRow(ctx, lockOrganization, string(id)).Scan(&status); err != nil {
		return err
	}
	if organizations.Status(status) != organizations.StatusActive {
		return directory.ErrOrganizationNotActive
	}
	return nil
}

func activate(ctx context.Context, tx pgx.Tx, id organizations.ID) error {
	tag, err := tx.Exec(ctx, activateOrganization, string(id), string(organizations.StatusActive),
		string(organizations.StatusPending))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return directory.ErrOrganizationNotPending
	}
	return nil
}

func insertAccepted(ctx context.Context, tx pgx.Tx, acceptance directory.Acceptance) error {
	user, membership := acceptance.User, acceptance.Membership
	if err := insertOrProveUser(ctx, tx, user); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, insertMembership, string(membership.ID), string(user.ID), string(acceptance.OrganizationID),
		membership.Name, membership.JobTitle, string(membership.Role), membershipActive, acceptance.AcceptedAt)
	return err
}
