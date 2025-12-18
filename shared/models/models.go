package models

import "time"

// Device represents a registered client device
type Device struct {
	ID        string    `json:"id" db:"id"`
	PublicKey string    `json:"public_key" db:"public_key"`
	Name      string    `json:"name" db:"name"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

// IPReport represents an IP address report from a client
type IPReport struct {
	DeviceID  string    `json:"device_id"`
	IP        string    `json:"ip"`
	Timestamp time.Time `json:"timestamp"`
	Signature string    `json:"signature"`
}

// ActiveIP represents a currently active IP address
type ActiveIP struct {
	DeviceID  string    `json:"device_id" db:"device_id"`
	DeviceName string   `json:"device_name" db:"device_name"`
	IP        string    `json:"ip" db:"ip"`
	LastSeen  time.Time `json:"last_seen" db:"last_seen"`
}

// RegistrationRequest represents a device registration request
type RegistrationRequest struct {
	DeviceID  string `json:"device_id"`
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
}

// CheckIPRequest is sent to validate if an IP is allowed
type CheckIPRequest struct {
	IP string `json:"ip"`
}

// CheckIPResponse returns whether an IP is whitelisted
type CheckIPResponse struct {
	Allowed    bool      `json:"allowed"`
	DeviceID   string    `json:"device_id,omitempty"`
	DeviceName string    `json:"device_name,omitempty"`
	LastSeen   time.Time `json:"last_seen,omitempty"`
}
