package main

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/clwillingham/ip-beacon/shared/models"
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
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS active_ips (
		device_id TEXT PRIMARY KEY,
		ip TEXT NOT NULL,
		last_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_active_ips_ip ON active_ips(ip);
	CREATE INDEX IF NOT EXISTS idx_active_ips_last_seen ON active_ips(last_seen);
	`

	_, err := d.db.Exec(schema)
	return err
}

// AddDevice adds a new device to the database
func (d *Database) AddDevice(device *models.Device) error {
	query := `INSERT INTO devices (id, public_key, name, created_at, updated_at) 
	          VALUES (?, ?, ?, ?, ?)`
	
	_, err := d.db.Exec(query, device.ID, device.PublicKey, device.Name, 
		device.CreatedAt, device.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to add device: %w", err)
	}

	return nil
}

// GetDevice retrieves a device by ID
func (d *Database) GetDevice(deviceID string) (*models.Device, error) {
	query := `SELECT id, public_key, name, created_at, updated_at 
	          FROM devices WHERE id = ?`
	
	var device models.Device
	err := d.db.QueryRow(query, deviceID).Scan(
		&device.ID, &device.PublicKey, &device.Name, 
		&device.CreatedAt, &device.UpdatedAt,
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
	query := `SELECT id, public_key, name, created_at, updated_at FROM devices`
	
	rows, err := d.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query devices: %w", err)
	}
	defer rows.Close()

	var devices []*models.Device
	for rows.Next() {
		var device models.Device
		if err := rows.Scan(&device.ID, &device.PublicKey, &device.Name, 
			&device.CreatedAt, &device.UpdatedAt); err != nil {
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

	var activeIPs []*models.ActiveIP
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
