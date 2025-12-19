package models

import "time"

// Device represents a registered client device
type Device struct {
	ID         string     `json:"id" db:"id"`
	PublicKey  string     `json:"public_key" db:"public_key"`
	Name       string     `json:"name" db:"name"`
	Status     string     `json:"status" db:"status"` // pending, approved, rejected
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at" db:"updated_at"`
	ApprovedAt *time.Time `json:"approved_at,omitempty" db:"approved_at"`
	ApprovedBy *string    `json:"approved_by,omitempty" db:"approved_by"`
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
	DeviceID   string    `json:"device_id" db:"device_id"`
	DeviceName string    `json:"device_name" db:"device_name"`
	IP         string    `json:"ip" db:"ip"`
	LastSeen   time.Time `json:"last_seen" db:"last_seen"`
}

// RegistrationRequest represents a device registration request
type RegistrationRequest struct {
	DeviceID  string `json:"device_id"`
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
	Token     string `json:"token"` // Required registration token
}

// Token represents a registration token
type Token struct {
	ID        string     `json:"id" db:"id"`
	TokenHash string     `json:"-" db:"token_hash"` // Never expose in JSON
	Name      string     `json:"name" db:"name"`
	Active    bool       `json:"active" db:"active"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty" db:"expires_at"`
}

// TokenCreateRequest represents a request to create a token
type TokenCreateRequest struct {
	Name      string     `json:"name"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// TokenCreateResponse is returned after token creation (only time token is shown)
type TokenCreateResponse struct {
	ID        string     `json:"id"`
	Token     string     `json:"token"` // Only returned on creation
	Name      string     `json:"name"`
	Active    bool       `json:"active"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// CheckIPRequest is sent to validate if an IP is allowed
type CheckIPRequest struct {
	IP string `json:"ip"`
}

// CheckIPResponse returns whether an IP is whitelisted
type CheckIPResponse struct {
	Allowed    bool      `json:"allowed"`
	Source     string    `json:"source,omitempty"`     // "ip_range" or "beacon"
	RangeName  string    `json:"range_name,omitempty"` // Name of the IP range (if source is ip_range)
	DeviceID   string    `json:"device_id,omitempty"`
	DeviceName string    `json:"device_name,omitempty"`
	LastSeen   time.Time `json:"last_seen,omitempty"`
}

// IPRange represents a static IP range configuration
type IPRange struct {
	Name    string `json:"name"`
	Range   string `json:"range"`
	Type    string `json:"type"`     // "cidr" or "range"
	IPCount int64  `json:"ip_count"` // number of IPs covered
}
