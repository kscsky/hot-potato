package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const orgColumns = `
	o.id::text, o.name, o.slug, COALESCE(o.created_by::text, ''),
	o.created_at, o.deleted_at
`

func scanOrganization(row interface {
	Scan(dest ...any) error
}, org *domain.Organization) error {
	return row.Scan(
		&org.ID, &org.Name, &org.Slug, &org.CreatedBy,
		&org.CreatedAt, &org.DeletedAt,
	)
}

func (s *Store) CreateOrganization(
	ctx context.Context, db DB, name, slug, createdBy string,
) (domain.Organization, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO organizations (name, slug, created_by)
		VALUES ($1, $2, $3::uuid)
		RETURNING id::text
	`, name, slug, createdBy).Scan(&id)
	if err != nil {
		return domain.Organization{}, err
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, 'owner')
	`, id, createdBy); err != nil {
		return domain.Organization{}, err
	}
	return s.OrganizationByID(ctx, db, id)
}

func (s *Store) OrganizationByID(
	ctx context.Context, db DB, orgID string,
) (domain.Organization, error) {
	var org domain.Organization
	err := scanOrganization(db.QueryRow(ctx, `
		SELECT `+orgColumns+`
		FROM organizations o
		WHERE o.id = $1::uuid AND o.deleted_at IS NULL
	`, orgID), &org)
	return org, err
}

func (s *Store) OrganizationForIdentifier(
	ctx context.Context, db DB, identifier string,
) (domain.Organization, error) {
	var org domain.Organization
	err := scanOrganization(db.QueryRow(ctx, `
		SELECT `+orgColumns+`
		FROM organizations o
		WHERE (o.slug = $1 OR o.id::text = $1) AND o.deleted_at IS NULL
	`, identifier), &org)
	return org, err
}

func (s *Store) OrganizationForUser(
	ctx context.Context, db DB, identifier, userID string,
) (domain.Organization, string, error) {
	var org domain.Organization
	var role string
	err := db.QueryRow(ctx, `
		SELECT `+orgColumns+`, m.role
		FROM organizations o
		JOIN organization_members m ON m.org_id = o.id AND m.user_id = $2::uuid
		WHERE (o.slug = $1 OR o.id::text = $1) AND o.deleted_at IS NULL
	`, identifier, userID).Scan(
		&org.ID, &org.Name, &org.Slug, &org.CreatedBy,
		&org.CreatedAt, &org.DeletedAt, &role,
	)
	return org, role, err
}

func (s *Store) OrganizationsForUser(
	ctx context.Context, db DB, userID string,
) ([]domain.Organization, error) {
	rows, err := db.Query(ctx, `
		SELECT `+orgColumns+`
		FROM organizations o
		JOIN organization_members m ON m.org_id = o.id
		WHERE m.user_id = $1::uuid AND o.deleted_at IS NULL
		ORDER BY o.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Organization{}
	for rows.Next() {
		var org domain.Organization
		if err := scanOrganization(rows, &org); err != nil {
			return nil, err
		}
		items = append(items, org)
	}
	return items, rows.Err()
}

func (s *Store) UpdateOrganization(
	ctx context.Context, db DB, orgID, name string,
) (domain.Organization, error) {
	_, err := db.Exec(ctx, `
		UPDATE organizations SET name = $2 WHERE id = $1::uuid AND deleted_at IS NULL
	`, orgID, name)
	if err != nil {
		return domain.Organization{}, err
	}
	return s.OrganizationByID(ctx, db, orgID)
}

func (s *Store) DeleteOrganization(ctx context.Context, db DB, orgID string) error {
	_, err := db.Exec(ctx, `
		UPDATE organizations SET deleted_at = now() WHERE id = $1::uuid
	`, orgID)
	return err
}

func (s *Store) OrganizationMembers(
	ctx context.Context, db DB, orgID string,
) ([]domain.OrganizationMember, error) {
	rows, err := db.Query(ctx, `
		SELECT m.org_id::text, m.user_id::text, u.display_name, u.email, m.role, m.created_at
		FROM organization_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1::uuid
		ORDER BY m.created_at ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.OrganizationMember{}
	for rows.Next() {
		var member domain.OrganizationMember
		if err := rows.Scan(
			&member.OrgID, &member.UserID, &member.DisplayName,
			&member.Email, &member.Role, &member.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, member)
	}
	return items, rows.Err()
}

func (s *Store) AddOrganizationMember(
	ctx context.Context, db DB, orgID, userID, role string,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, $3)
		ON CONFLICT (org_id, user_id) DO UPDATE SET role = EXCLUDED.role
	`, orgID, userID, role)
	return err
}

func (s *Store) UpdateOrganizationMemberRole(
	ctx context.Context, db DB, orgID, userID, role string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE organization_members SET role = $3
		WHERE org_id = $1::uuid AND user_id = $2::uuid
	`, orgID, userID, role)
	return err
}

func (s *Store) RemoveOrganizationMember(
	ctx context.Context, db DB, orgID, userID string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM organization_members WHERE org_id = $1::uuid AND user_id = $2::uuid
	`, orgID, userID)
	return err
}

func (s *Store) CountOrganizationOwners(
	ctx context.Context, db DB, orgID string,
) (int, error) {
	var count int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM organization_members
		WHERE org_id = $1::uuid AND role = 'owner'
	`, orgID).Scan(&count)
	return count, err
}

func (s *Store) OrganizationWorkspaceIDs(
	ctx context.Context, db DB, orgID string,
) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT workspace_id::text FROM organization_workspaces
		WHERE org_id = $1::uuid ORDER BY created_at ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		items = append(items, id)
	}
	return items, rows.Err()
}

func (s *Store) BindOrganizationWorkspace(
	ctx context.Context, db DB, orgID, workspaceID string,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO organization_workspaces (org_id, workspace_id)
		VALUES ($1::uuid, $2::uuid) ON CONFLICT DO NOTHING
	`, orgID, workspaceID)
	return err
}

func (s *Store) UnbindOrganizationWorkspace(
	ctx context.Context, db DB, orgID, workspaceID string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM organization_workspaces
		WHERE org_id = $1::uuid AND workspace_id = $2::uuid
	`, orgID, workspaceID)
	return err
}

func (s *Store) OrganizationSSO(
	ctx context.Context, db DB, orgID string,
) (issuer, clientID, encryptedSecret string, enabled, enforce bool, err error) {
	err = db.QueryRow(ctx, `
		SELECT issuer, client_id, client_secret, enabled, enforce
		FROM org_sso_configs WHERE org_id = $1::uuid
	`, orgID).Scan(&issuer, &clientID, &encryptedSecret, &enabled, &enforce)
	return issuer, clientID, encryptedSecret, enabled, enforce, err
}

func (s *Store) UpsertOrganizationSSO(
	ctx context.Context, db DB,
	orgID, issuer, clientID, encryptedSecret string, enabled, enforce bool,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO org_sso_configs (org_id, issuer, client_id, client_secret, enabled, enforce)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		ON CONFLICT (org_id) DO UPDATE
		SET issuer = EXCLUDED.issuer, client_id = EXCLUDED.client_id,
		    client_secret = EXCLUDED.client_secret, enabled = EXCLUDED.enabled,
		    enforce = EXCLUDED.enforce, updated_at = now()
	`, orgID, issuer, clientID, encryptedSecret, enabled, enforce)
	return err
}

func (s *Store) DeleteOrganizationSSO(ctx context.Context, db DB, orgID string) error {
	_, err := db.Exec(ctx, `DELETE FROM org_sso_configs WHERE org_id = $1::uuid`, orgID)
	return err
}

func (s *Store) CreateOrganizationSSOState(
	ctx context.Context, db DB,
	state, orgID, nonce, redirectURI string, expiresAt time.Time,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO org_sso_states (state, org_id, nonce, redirect_uri, expires_at)
		VALUES ($1, $2::uuid, $3, $4, $5)
	`, state, orgID, nonce, redirectURI, expiresAt)
	return err
}

func (s *Store) ConsumeOrganizationSSOState(
	ctx context.Context, db DB, state string,
) (orgID, nonce, redirectURI string, err error) {
	err = db.QueryRow(ctx, `
		DELETE FROM org_sso_states
		WHERE state = $1 AND expires_at > now()
		RETURNING org_id::text, nonce, redirect_uri
	`, state).Scan(&orgID, &nonce, &redirectURI)
	return orgID, nonce, redirectURI, err
}

func (s *Store) AddOrganizationDomain(
	ctx context.Context, db DB, orgID, domainName, token string,
) (domain.OrgDomain, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO org_domains (org_id, domain, verify_token)
		VALUES ($1::uuid, $2, $3)
		RETURNING id::text
	`, orgID, domainName, token).Scan(&id)
	if err != nil {
		return domain.OrgDomain{}, err
	}
	return s.OrganizationDomainByID(ctx, db, orgID, id)
}

func (s *Store) OrganizationDomainByID(
	ctx context.Context, db DB, orgID, domainID string,
) (domain.OrgDomain, error) {
	var item domain.OrgDomain
	err := db.QueryRow(ctx, `
		SELECT id::text, org_id::text, domain, verify_token, verified_at, created_at
		FROM org_domains WHERE id = $1::uuid AND org_id = $2::uuid
	`, domainID, orgID).Scan(
		&item.ID, &item.OrgID, &item.Domain, &item.VerifyToken,
		&item.VerifiedAt, &item.CreatedAt,
	)
	return item, err
}

func (s *Store) OrganizationDomains(
	ctx context.Context, db DB, orgID string,
) ([]domain.OrgDomain, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, org_id::text, domain, verify_token, verified_at, created_at
		FROM org_domains WHERE org_id = $1::uuid ORDER BY created_at ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.OrgDomain{}
	for rows.Next() {
		var item domain.OrgDomain
		if err := rows.Scan(
			&item.ID, &item.OrgID, &item.Domain, &item.VerifyToken,
			&item.VerifiedAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) MarkOrganizationDomainVerified(
	ctx context.Context, db DB, orgID, domainID string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE org_domains SET verified_at = now()
		WHERE id = $1::uuid AND org_id = $2::uuid
	`, domainID, orgID)
	return err
}

func (s *Store) DeleteOrganizationDomain(
	ctx context.Context, db DB, orgID, domainID string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM org_domains WHERE id = $1::uuid AND org_id = $2::uuid
	`, domainID, orgID)
	return err
}

func (s *Store) VerifiedOrganizationDomainByName(
	ctx context.Context, db DB, orgID, domainName string,
) (domain.OrgDomain, error) {
	var item domain.OrgDomain
	err := db.QueryRow(ctx, `
		SELECT id::text, org_id::text, domain, verify_token, verified_at, created_at
		FROM org_domains WHERE org_id = $1::uuid AND domain = $2
	`, orgID, domainName).Scan(
		&item.ID, &item.OrgID, &item.Domain, &item.VerifyToken,
		&item.VerifiedAt, &item.CreatedAt,
	)
	return item, err
}

func (s *Store) VerifiedOrganizationForEmailDomain(
	ctx context.Context, db DB, domainName string,
) (domain.Organization, error) {
	var org domain.Organization
	err := scanOrganization(db.QueryRow(ctx, `
		SELECT `+orgColumns+`
		FROM organizations o
		JOIN org_domains d ON d.org_id = o.id
		WHERE d.domain = $1 AND d.verified_at IS NOT NULL AND o.deleted_at IS NULL
	`, domainName), &org)
	return org, err
}

func (s *Store) OrganizationSubscription(
	ctx context.Context, db DB, orgID string,
) (domain.OrgSubscription, error) {
	var sub domain.OrgSubscription
	err := db.QueryRow(ctx, `
		SELECT org_id::text, plan, status, external_id, external_customer_id,
		       provider, current_period_end, grace_until, updated_at
		FROM organization_subscriptions WHERE org_id = $1::uuid
	`, orgID).Scan(
		&sub.OrgID, &sub.Plan, &sub.Status, &sub.ExternalID,
		&sub.ExternalCustomerID, &sub.Provider,
		&sub.CurrentPeriodEnd, &sub.GraceUntil, &sub.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return domain.OrgSubscription{
			OrgID: orgID, Plan: "free", Status: "active",
			Provider: "custom", UpdatedAt: time.Now(),
		}, nil
	}
	return sub, err
}

func (s *Store) OrganizationForWorkspace(
	ctx context.Context, db DB, workspaceID string,
) (domain.Organization, bool, error) {
	var org domain.Organization
	err := scanOrganization(db.QueryRow(ctx, `
		SELECT `+orgColumns+`
		FROM organizations o
		JOIN organization_workspaces ow ON ow.org_id = o.id
		WHERE ow.workspace_id = $1::uuid AND o.deleted_at IS NULL
		LIMIT 1
	`, workspaceID), &org)
	if err == pgx.ErrNoRows {
		return domain.Organization{}, false, nil
	}
	if err != nil {
		return domain.Organization{}, false, err
	}
	return org, true, nil
}

func (s *Store) OrganizationByExternalSubscription(
	ctx context.Context, db DB, provider, externalID string,
) (domain.Organization, bool, error) {
	var org domain.Organization
	err := scanOrganization(db.QueryRow(ctx, `
		SELECT `+orgColumns+`
		FROM organizations o
		JOIN organization_subscriptions sub ON sub.org_id = o.id
		WHERE sub.provider = $1 AND sub.external_id = $2
		  AND o.deleted_at IS NULL
		LIMIT 1
	`, provider, externalID), &org)
	if err == pgx.ErrNoRows {
		return domain.Organization{}, false, nil
	}
	if err != nil {
		return domain.Organization{}, false, err
	}
	return org, true, nil
}

func (s *Store) UpsertStripeSubscription(
	ctx context.Context, db DB,
	orgID, plan, status, subscriptionID, customerID string,
	currentPeriodEnd, graceUntil *time.Time,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO organization_subscriptions (
			org_id, plan, status, external_id, external_customer_id,
			provider, current_period_end, grace_until
		)
		VALUES ($1::uuid, $2, $3, $4, $5, 'stripe', $6, $7)
		ON CONFLICT (org_id) DO UPDATE
		SET plan = EXCLUDED.plan, status = EXCLUDED.status,
		    external_id = EXCLUDED.external_id,
		    external_customer_id = EXCLUDED.external_customer_id,
		    provider = 'stripe',
		    current_period_end = EXCLUDED.current_period_end,
		    grace_until = EXCLUDED.grace_until,
		    updated_at = now()
	`, orgID, plan, status, subscriptionID, customerID, currentPeriodEnd, graceUntil)
	return err
}

func (s *Store) UpsertOrganizationSubscription(
	ctx context.Context, db DB,
	orgID, plan, status, externalID string, currentPeriodEnd *time.Time,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO organization_subscriptions (
			org_id, plan, status, external_id, current_period_end
		)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (org_id) DO UPDATE
		SET plan = EXCLUDED.plan, status = EXCLUDED.status,
		    external_id = EXCLUDED.external_id,
		    current_period_end = EXCLUDED.current_period_end, updated_at = now()
	`, orgID, plan, status, externalID, currentPeriodEnd)
	return err
}

func (s *Store) InsertBillingEvent(ctx context.Context, db DB, eventID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO billing_webhook_events (id) VALUES ($1) ON CONFLICT DO NOTHING
	`, eventID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) OrganizationUsage(
	ctx context.Context, db DB, orgID string,
) (domain.OrgUsage, error) {
	var usage domain.OrgUsage
	err := db.QueryRow(ctx, `
		SELECT
		    (SELECT count(*) FROM organization_workspaces WHERE org_id = $1::uuid)::int,
		    (SELECT count(*) FROM organization_members WHERE org_id = $1::uuid)::int,
		    (SELECT count(*) FROM issues i
		     JOIN organization_workspaces ow ON ow.workspace_id = i.workspace_id
		     WHERE ow.org_id = $1::uuid)::int,
		    (
		        (SELECT count(*) FROM runs r
		         JOIN organization_workspaces ow ON ow.workspace_id = r.workspace_id
		         WHERE ow.org_id = $1::uuid
		           AND r.created_at >= date_trunc('month', now()))
		        + (SELECT count(*) FROM agent_invocations inv
		           JOIN organization_workspaces ow ON ow.workspace_id = inv.workspace_id
		           WHERE ow.org_id = $1::uuid
		             AND inv.created_at >= date_trunc('month', now()))
		    )::int
	`, orgID).Scan(
		&usage.Workspaces, &usage.Members, &usage.Issues, &usage.Runs,
	)
	return usage, err
}
