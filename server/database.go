package main

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/clwillingham/ip-beacon/shared/models"
	_ "github.com/mattn/go-sqlite3"
)

// Database handles all database operations
type Database struct {
	db *sql.DB
}

// NewDatabase creates a new database connection and initializes schema
func NewDatabase(path string) (*Database, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	d := &Database{db: db}
	if err := d.initSchema(); err != nil {
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return d, nil
}

// initSchema creates the database tables
func (d *Database) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS devices (
		id TEXT PRIMARY KEY,
		public_key TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		approved_at TIMESTAMP,
		approved_by TEXT
	);

	CREATE TABLE IF NOT EXISTS active_ips (
		device_id TEXT PRIMARY KEY,
		ip TEXT NOT NULL,
		last_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS tokens (
		id TEXT PRIMARY KEY,
		token_hash TEXT NOT NULL,
		name TEXT NOT NULL,
		active INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		expires_at TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_active_ips_ip ON active_ips(ip);
	CREATE INDEX IF NOT EXISTS idx_active_ips_last_seen ON active_ips(last_seen);
	CREATE INDEX IF NOT EXISTS idx_devices_status ON devices(status);
	CREATE INDEX IF NOT EXISTS idx_tokens_active ON tokens(active);
	`

	_, err := d.db.Exec(schema)
	return err
}

// AddDevice adds a new device to the database
func (d *Database) AddDevice(device *models.Device) error {
	query := `INSERT INTO devices (id, public_key, name, status, created_at, updated_at, approved_at, approved_by) 
	          VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := d.db.Exec(query, device.ID, device.PublicKey, device.Name, device.Status,
		device.CreatedAt, device.UpdatedAt, device.ApprovedAt, device.ApprovedBy)
	if err != nil {
		return fmt.Errorf("failed to add device: %w", err)
	}

	return nil
}

// GetDevice retrieves a device by ID
func (d *Database) GetDevice(deviceID string) (*models.Device, error) {
	query := `SELECT id, public_key, name, status, created_at, updated_at, approved_at, approved_by
	          FROM devices WHERE id = ?`

	var device models.Device
	err := d.db.QueryRow(query, deviceID).Scan(
		&device.ID, &device.PublicKey, &device.Name, &device.Status,
		&device.CreatedAt, &device.UpdatedAt, &device.ApprovedAt, &device.ApprovedBy,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("device not found")
		}
		return nil, fmt.Errorf("failed to get device: %w", err)
	}

	return &device, nil
}

// GetAllDevices retrieves all devices
func (d *Database) GetAllDevices() ([]*models.Device, error) {
	query := `SELECT id, public_key, name, status, created_at, updated_at, approved_at, approved_by 
	          FROM devices ORDER BY created_at DESC`

	rows, err := d.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query devices: %w", err)
	}
	defer rows.Close()

	devices := make([]*models.Device, 0)
	for rows.Next() {
		var device models.Device
		if err := rows.Scan(&device.ID, &device.PublicKey, &device.Name, &device.Status,
			&device.CreatedAt, &device.UpdatedAt, &device.ApprovedAt, &device.ApprovedBy); err != nil {
			return nil, fmt.Errorf("failed to scan device: %w", err)
		}
		devices = append(devices, &device)
	}

	return devices, nil
}

// DeleteDevice removes a device and its IP records
func (d *Database) DeleteDevice(deviceID string) error {
	_, err := d.db.Exec("DELETE FROM devices WHERE id = ?", deviceID)
	if err != nil {
		return fmt.Errorf("failed to delete device: %w", err)
	}
	return nil
}

// UpdateIP updates or inserts an IP for a device
func (d *Database) UpdateIP(deviceID, ip string) error {
	query := `INSERT INTO active_ips (device_id, ip, last_seen) 
	          VALUES (?, ?, ?) 
	          ON CONFLICT(device_id) 
	          DO UPDATE SET ip = excluded.ip, last_seen = excluded.last_seen`

	_, err := d.db.Exec(query, deviceID, ip, time.Now())
	if err != nil {
		return fmt.Errorf("failed to update IP: %w", err)
	}

	return nil
}

// GetActiveIPs retrieves all active IPs
func (d *Database) GetActiveIPs() ([]*models.ActiveIP, error) {
	query := `
		SELECT ai.device_id, d.name, ai.ip, ai.last_seen 
		FROM active_ips ai
		JOIN devices d ON ai.device_id = d.id
		ORDER BY ai.last_seen DESC
	`

	rows, err := d.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query active IPs: %w", err)
	}
	defer rows.Close()

	activeIPs := make([]*models.ActiveIP, 0)
	for rows.Next() {
		var activeIP models.ActiveIP
		if err := rows.Scan(&activeIP.DeviceID, &activeIP.DeviceName,
			&activeIP.IP, &activeIP.LastSeen); err != nil {
			return nil, fmt.Errorf("failed to scan active IP: %w", err)
		}
		activeIPs = append(activeIPs, &activeIP)
	}

	return activeIPs, nil
}

// CheckIP checks if an IP is in the whitelist
func (d *Database) CheckIP(ip string) (*models.ActiveIP, error) {
	query := `
		SELECT ai.device_id, d.name, ai.ip, ai.last_seen 
		FROM active_ips ai
		JOIN devices d ON ai.device_id = d.id
		WHERE ai.ip = ?
	`

	var activeIP models.ActiveIP
	err := d.db.QueryRow(query, ip).Scan(
		&activeIP.DeviceID, &activeIP.DeviceName,
		&activeIP.IP, &activeIP.LastSeen,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to check IP: %w", err)
	}

	return &activeIP, nil
}

// CleanupExpiredIPs removes IPs that haven't checked in within the expiration period
func (d *Database) CleanupExpiredIPs(expirationMinutes int) (int, error) {
	query := `DELETE FROM active_ips WHERE last_seen < ?`

	cutoff := time.Now().Add(-time.Duration(expirationMinutes) * time.Minute)
	result, err := d.db.Exec(query, cutoff)
	if err != nil {
		return 0, fmt.Errorf("failed to cleanup expired IPs: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	return int(rowsAffected), nil
}

// Close closes the database connection
func (d *Database) Close() error {
	return d.db.Close()
}

// ApproveDevice approves a pending device
func (d *Database) ApproveDevice(deviceID, approvedBy string) error {
	now := time.Now()
	query := `UPDATE devices SET status = 'approved', approved_at = ?, approved_by = ?, updated_at = ? 
	          WHERE id = ?`

	_, err := d.db.Exec(query, now, approvedBy, now, deviceID)
	if err != nil {
		return fmt.Errorf("failed to approve device: %w", err)
	}
	return nil
}

// RejectDevice rejects a pending device
func (d *Database) RejectDevice(deviceID string) error {
	query := `UPDATE devices SET status = 'rejected', updated_at = ? WHERE id = ?`

	_, err := d.db.Exec(query, time.Now(), deviceID)
	if err != nil {
		return fmt.Errorf("failed to reject device: %w", err)
	}
	return nil
}

// GetPendingDevices retrieves all pending devices
func (d *Database) GetPendingDevices() ([]*models.Device, error) {
	query := `SELECT id, public_key, name, status, created_at, updated_at, approved_at, approved_by 
	          FROM devices WHERE status = 'pending' ORDER BY created_at DESC`

	rows, err := d.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending devices: %w", err)
	}
	defer rows.Close()

	devices := make([]*models.Device, 0)
	for rows.Next() {
		var device models.Device
		if err := rows.Scan(&device.ID, &device.PublicKey, &device.Name, &device.Status,
			&device.CreatedAt, &device.UpdatedAt, &device.ApprovedAt, &device.ApprovedBy); err != nil {
			return nil, fmt.Errorf("failed to scan device: %w", err)
		}
		devices = append(devices, &device)
	}

	return devices, nil
}

// Token management functions

// CreateToken creates a new registration token
func (d *Database) CreateToken(token *models.Token) error {
	query := `INSERT INTO tokens (id, token_hash, name, active, created_at, expires_at) 
	          VALUES (?, ?, ?, ?, ?, ?)`

	_, err := d.db.Exec(query, token.ID, token.TokenHash, token.Name, token.Active,
		token.CreatedAt, token.ExpiresAt)
	if err != nil {
		return fmt.Errorf("failed to create token: %w", err)
	}
	return nil
}

// GetTokenByID retrieves a token by its ID
func (d *Database) GetTokenByID(tokenID string) (*models.Token, error) {
	query := `SELECT id, token_hash, name, active, created_at, expires_at 
	          FROM tokens WHERE id = ?`

	var token models.Token
	err := d.db.QueryRow(query, tokenID).Scan(
		&token.ID, &token.TokenHash, &token.Name, &token.Active,
		&token.CreatedAt, &token.ExpiresAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("token not found")
		}
		return nil, fmt.Errorf("failed to get token: %w", err)
	}

	return &token, nil
}

// GetAllTokens retrieves all tokens
func (d *Database) GetAllTokens() ([]*models.Token, error) {
	query := `SELECT id, token_hash, name, active, created_at, expires_at 
	          FROM tokens ORDER BY created_at DESC`

	rows, err := d.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query tokens: %w", err)
	}
	defer rows.Close()

	tokens := make([]*models.Token, 0)
	for rows.Next() {
		var token models.Token
		if err := rows.Scan(&token.ID, &token.TokenHash, &token.Name, &token.Active,
			&token.CreatedAt, &token.ExpiresAt); err != nil {
			return nil, fmt.Errorf("failed to scan token: %w", err)
		}
		tokens = append(tokens, &token)
	}

	return tokens, nil
}

// UpdateToken updates a token's active status
func (d *Database) UpdateToken(tokenID string, active bool) error {
	query := `UPDATE tokens SET active = ? WHERE id = ?`

	_, err := d.db.Exec(query, active, tokenID)
	if err != nil {
		return fmt.Errorf("failed to update token: %w", err)
	}
	return nil
}

// DeleteToken deletes a token
func (d *Database) DeleteToken(tokenID string) error {
	_, err := d.db.Exec("DELETE FROM tokens WHERE id = ?", tokenID)
	if err != nil {
		return fmt.Errorf("failed to delete token: %w", err)
	}
	return nil
}

// ValidateTokenHash checks if a token is valid by comparing against stored hash
func (d *Database) ValidateTokenHash(tokenID, tokenValue string) (*models.Token, bool) {
	token, err := d.GetTokenByID(tokenID)
	if err != nil {
		return nil, false // Token doesn't exist
	}

	// Check if active
	if !token.Active {
		return nil, false
	}

	// Check if expired
	if token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now()) {
		return nil, false
	}

	return token, true
}
