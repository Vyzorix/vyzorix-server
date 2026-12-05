package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

// ProviderConnectionRepository is the SQL persistence for member provider links.
type ProviderConnectionRepository struct {
	db *sql.DB
}

// NewProviderConnectionRepository creates a ProviderConnectionRepository.
func NewProviderConnectionRepository(db *sql.DB) *ProviderConnectionRepository {
	return &ProviderConnectionRepository{db: db}
}

// Save upserts a member's provider connection.
func (r *ProviderConnectionRepository) Save(ctx context.Context, connection *notification.ProviderConnection) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO provider_connections (
			id, org_id, user_id, provider, label, secret, created_at, updated_at,
			auth_kind, access_token, refresh_token, token_expires_at,
			account_id, account_name, account_subdomain, user_email, service_id, service_name
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(org_id, user_id, provider) DO UPDATE SET
			label = excluded.label,
			secret = excluded.secret,
			auth_kind = excluded.auth_kind,
			access_token = excluded.access_token,
			refresh_token = excluded.refresh_token,
			token_expires_at = excluded.token_expires_at,
			account_id = excluded.account_id,
			account_name = excluded.account_name,
			account_subdomain = excluded.account_subdomain,
			user_email = excluded.user_email,
			service_id = excluded.service_id,
			service_name = excluded.service_name,
			updated_at = excluded.updated_at
	`, connection.ID, connection.OrgID, connection.UserID, string(connection.Provider),
		connection.Label, connection.Secret,
		connection.CreatedAt.UnixMilli(), connection.UpdatedAt.UnixMilli(),
		connection.AuthKind, connection.AccessToken, connection.RefreshToken,
		millisOrZero(connection.TokenExpiresAt),
		connection.AccountID, connection.AccountName, connection.AccountSubdomain,
		connection.UserEmail, connection.ServiceID, connection.ServiceName)
	return err
}

// millisOrZero renders a zero time as 0 instead of the Unix epoch.
func millisOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

const providerConnectionColumns = `id, org_id, user_id, provider, label, secret, created_at, updated_at,
	auth_kind, access_token, refresh_token, token_expires_at,
	account_id, account_name, account_subdomain, user_email, service_id, service_name`

func scanProviderConnection(scanner interface{ Scan(...any) error }) (*notification.ProviderConnection, error) {
	var connection notification.ProviderConnection
	var provider string
	var createdAt, updatedAt, tokenExpiresAt int64
	if err := scanner.Scan(&connection.ID, &connection.OrgID, &connection.UserID, &provider,
		&connection.Label, &connection.Secret, &createdAt, &updatedAt,
		&connection.AuthKind, &connection.AccessToken, &connection.RefreshToken, &tokenExpiresAt,
		&connection.AccountID, &connection.AccountName, &connection.AccountSubdomain,
		&connection.UserEmail, &connection.ServiceID, &connection.ServiceName); err != nil {
		return nil, err
	}
	connection.Provider = notification.Provider(provider)
	connection.CreatedAt = time.UnixMilli(createdAt)
	connection.UpdatedAt = time.UnixMilli(updatedAt)
	if tokenExpiresAt > 0 {
		connection.TokenExpiresAt = time.UnixMilli(tokenExpiresAt)
	}
	return &connection, nil
}

// Get returns one member's connection.
func (r *ProviderConnectionRepository) Get(ctx context.Context, orgID, userID string, provider notification.Provider) (*notification.ProviderConnection, error) {
	connection, err := scanProviderConnection(r.db.QueryRowContext(ctx,
		`SELECT `+providerConnectionColumns+` FROM provider_connections WHERE org_id = ? AND user_id = ? AND provider = ?`,
		orgID, userID, string(provider)))
	if err == sql.ErrNoRows {
		return nil, notification.ErrProviderConnectionNotFound
	}
	return connection, err
}

// ListByUser returns a member's connections.
func (r *ProviderConnectionRepository) ListByUser(ctx context.Context, orgID, userID string) ([]*notification.ProviderConnection, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+providerConnectionColumns+` FROM provider_connections WHERE org_id = ? AND user_id = ? ORDER BY provider`,
		orgID, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var connections []*notification.ProviderConnection
	for rows.Next() {
		connection, err := scanProviderConnection(rows)
		if err != nil {
			return nil, err
		}
		connections = append(connections, connection)
	}
	return connections, rows.Err()
}

// ListByProvider returns every member connected to a provider in the org.
func (r *ProviderConnectionRepository) ListByProvider(ctx context.Context, orgID string, provider notification.Provider) ([]*notification.ProviderConnection, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+providerConnectionColumns+` FROM provider_connections WHERE org_id = ? AND provider = ? ORDER BY label, user_id`,
		orgID, string(provider))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var connections []*notification.ProviderConnection
	for rows.Next() {
		connection, err := scanProviderConnection(rows)
		if err != nil {
			return nil, err
		}
		connections = append(connections, connection)
	}
	return connections, rows.Err()
}

// Delete removes a member's connection.
func (r *ProviderConnectionRepository) Delete(ctx context.Context, orgID, userID string, provider notification.Provider) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM provider_connections WHERE org_id = ? AND user_id = ? AND provider = ?`,
		orgID, userID, string(provider))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
