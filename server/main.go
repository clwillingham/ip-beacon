package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/clwillingham/ip-beacon/shared/crypto"
	"github.com/clwillingham/ip-beacon/shared/models"
)

// rateLimiter tracks failed registration attempts by IP
type rateLimiter struct {
	attempts map[string][]time.Time
	mu       sync.RWMutex
}

// newRateLimiter creates a new rate limiter
func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		attempts: make(map[string][]time.Time),
	}
}

// allow checks if an IP is allowed to make a request
func (rl *rateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	windowStart := now.Add(-15 * time.Minute)

	// Clean up old attempts
	attempts := rl.attempts[ip]
	validAttempts := []time.Time{}
	for _, t := range attempts {
		if t.After(windowStart) {
			validAttempts = append(validAttempts, t)
		}
	}
	rl.attempts[ip] = validAttempts

	// Check if limit exceeded
	if len(validAttempts) >= 5 {
		return false
	}

	// Record this attempt
	rl.attempts[ip] = append(validAttempts, now)
	return true
}

type Server struct {
	db                *Database
	expirationMinutes int
	rateLimiter       *rateLimiter
	ipRangeManager    *IPRangeManager
}

func main() {
	dbPath := flag.String("db", "ip-beacon.db", "Path to SQLite database")
	port := flag.String("port", "8080", "Port to listen on")
	expiration := flag.Int("expiration", 15, "IP expiration time in minutes (default 15)")
	ipRangesPath := flag.String("ip-ranges", "", "Path to IP ranges JSON config file (optional)")
	flag.Parse()

	// Initialize database
	db, err := NewDatabase(*dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Initialize IP range manager
	ipRangeManager, err := NewIPRangeManager(*ipRangesPath)
	if err != nil {
		log.Fatalf("Failed to initialize IP range manager: %v", err)
	}

	// Log loaded IP ranges
	ranges := ipRangeManager.GetRanges()
	if len(ranges) > 0 {
		log.Printf("Loaded %d IP range(s):", len(ranges))
		for _, r := range ranges {
			log.Printf("  - %s: %s (%s, %d IPs)", r.Name, r.Range, r.Type, r.IPCount)
		}
	} else {
		log.Println("No IP ranges configured")
	}

	server := &Server{
		db:                db,
		expirationMinutes: *expiration,
		rateLimiter:       newRateLimiter(),
		ipRangeManager:    ipRangeManager,
	}

	// Start cleanup goroutine
	go server.cleanupLoop()

	// Setup HTTP routes
	http.HandleFunc("/api/register", server.handleRegister)
	http.HandleFunc("/api/report", server.handleReport)
	http.HandleFunc("/api/check", server.handleCheck)
	http.HandleFunc("/api/devices", server.handleDevices)
	http.HandleFunc("/api/devices/", server.handleDeviceDetail)
	http.HandleFunc("/api/devices/pending", server.handlePendingDevices)
	http.HandleFunc("/api/devices/approve/", server.handleApproveDevice)
	http.HandleFunc("/api/devices/reject/", server.handleRejectDevice)
	http.HandleFunc("/api/ips", server.handleActiveIPs)
	http.HandleFunc("/api/tokens", server.handleTokens)
	http.HandleFunc("/api/tokens/", server.handleTokenDetail)
	http.HandleFunc("/api/ip-ranges", server.handleIPRanges)
	http.HandleFunc("/", server.handleUI)

	log.Printf("Server starting on port %s", *port)
	log.Printf("IP expiration set to %d minutes", *expiration)
	if err := http.ListenAndServe(":"+*port, nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// cleanupLoop periodically removes expired IPs
func (s *Server) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		count, err := s.db.CleanupExpiredIPs(s.expirationMinutes)
		if err != nil {
			log.Printf("Failed to cleanup expired IPs: %v", err)
		} else if count > 0 {
			log.Printf("Cleaned up %d expired IP(s)", count)
		}
	}
}

// handleRegister handles device registration
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get client IP for rate limiting
	clientIP := r.RemoteAddr
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		clientIP = strings.Split(forwarded, ",")[0]
	}

	var req models.RegistrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate required fields (token is now required)
	if req.DeviceID == "" || req.PublicKey == "" || req.Name == "" || req.Token == "" {
		http.Error(w, "Missing required fields", http.StatusBadRequest)
		return
	}

	// Parse token format: "tokenID:tokenValue"
	parts := strings.SplitN(req.Token, ":", 2)
	if len(parts) != 2 {
		// Rate limit failed attempts
		if !s.rateLimiter.allow(clientIP) {
			log.Printf("Rate limit exceeded for IP: %s", clientIP)
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
			return
		}
		log.Printf("Invalid token format for device: %s", req.DeviceID)
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	tokenID := parts[0]
	tokenValue := parts[1]

	// Validate token hash
	token, valid := s.db.ValidateTokenHash(tokenID, tokenValue)
	if !valid || token == nil {
		// Rate limit failed attempts
		if !s.rateLimiter.allow(clientIP) {
			log.Printf("Rate limit exceeded for IP: %s", clientIP)
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
			return
		}
		log.Printf("Invalid token provided for device: %s (tokenID: %s)", req.DeviceID, tokenID)
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	// Verify token hash matches
	if !crypto.ValidateToken(tokenValue, token.TokenHash) {
		// Rate limit failed attempts
		if !s.rateLimiter.allow(clientIP) {
			log.Printf("Rate limit exceeded for IP: %s", clientIP)
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
			return
		}
		log.Printf("Token hash validation failed for device: %s", req.DeviceID)
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	// Token is valid, auto-approve
	approvedByValue := "token:" + tokenID
	approvedBy := &approvedByValue
	now := time.Now()

	// Create device
	device := &models.Device{
		ID:         req.DeviceID,
		PublicKey:  req.PublicKey,
		Name:       req.Name,
		Status:     "approved",
		CreatedAt:  now,
		UpdatedAt:  now,
		ApprovedAt: &now,
		ApprovedBy: approvedBy,
	}

	if err := s.db.AddDevice(device); err != nil {
		log.Printf("Failed to register device: %v", err)
		http.Error(w, "Failed to register device", http.StatusInternalServerError)
		return
	}

	// Delete token after successful registration (one-time use)
	if err := s.db.DeleteToken(tokenID); err != nil {
		log.Printf("Warning: Failed to delete token after registration: %v", err)
		// Don't fail the registration, just log the warning
	}

	log.Printf("Device registered and auto-approved: %s (%s) - Token deleted: %s", device.Name, device.ID, tokenID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":        "success",
		"message":       "Device registered and approved",
		"device_status": "approved",
	})
}

// handleReport handles IP reports from clients
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var report models.IPReport
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Get device to verify signature and status
	device, err := s.db.GetDevice(report.DeviceID)
	if err != nil {
		http.Error(w, "Device not found", http.StatusNotFound)
		return
	}

	// Check if device is approved
	if device.Status != "approved" {
		http.Error(w, fmt.Sprintf("Device not approved (status: %s)", device.Status), http.StatusForbidden)
		return
	}

	// Verify signature
	message := []byte(fmt.Sprintf("%s:%s:%d", report.DeviceID, report.IP, report.Timestamp.Unix()))
	valid, err := crypto.Verify(message, report.Signature, device.PublicKey)
	if err != nil || !valid {
		log.Printf("Invalid signature for device %s", report.DeviceID)
		http.Error(w, "Invalid signature", http.StatusUnauthorized)
		return
	}

	// Update IP
	if err := s.db.UpdateIP(report.DeviceID, report.IP); err != nil {
		log.Printf("Failed to update IP: %v", err)
		http.Error(w, "Failed to update IP", http.StatusInternalServerError)
		return
	}

	log.Printf("IP updated: %s -> %s", device.Name, report.IP)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "success",
	})
}

// handleCheck checks if an IP is whitelisted (for Traefik ForwardAuth)
func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	// Get IP from X-Forwarded-For or query parameter
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.URL.Query().Get("ip")
	}
	if ip == "" {
		// Extract from remote address
		ip = strings.Split(r.RemoteAddr, ":")[0]
	}

	// First, check if IP is in a configured static range
	allowed, rangeName := s.ipRangeManager.IsAllowed(ip)
	if allowed {
		log.Printf("IP %s allowed via IP range: %s", ip, rangeName)
		response := models.CheckIPResponse{
			Allowed:   true,
			Source:    "ip_range",
			RangeName: rangeName,
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(response)
		return
	}

	// If not in a static range, check beacon database
	activeIP, err := s.db.CheckIP(ip)
	if err != nil {
		log.Printf("Error checking IP: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	response := models.CheckIPResponse{
		Allowed: activeIP != nil,
	}

	if activeIP != nil {
		response.Source = "beacon"
		response.DeviceID = activeIP.DeviceID
		response.DeviceName = activeIP.DeviceName
		response.LastSeen = activeIP.LastSeen
		w.WriteHeader(http.StatusOK)
	} else {
		w.WriteHeader(http.StatusForbidden)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleDevices returns all registered devices
func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		devices, err := s.db.GetAllDevices()
		if err != nil {
			http.Error(w, "Failed to get devices", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(devices)
	} else {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleDeviceDetail handles operations on individual devices
func (s *Server) handleDeviceDetail(w http.ResponseWriter, r *http.Request) {
	deviceID := strings.TrimPrefix(r.URL.Path, "/api/devices/")

	if r.Method == http.MethodDelete {
		if err := s.db.DeleteDevice(deviceID); err != nil {
			http.Error(w, "Failed to delete device", http.StatusInternalServerError)
			return
		}

		log.Printf("Device deleted: %s", deviceID)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "success",
		})
	} else {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleActiveIPs returns all active IPs
func (s *Server) handleActiveIPs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	activeIPs, err := s.db.GetActiveIPs()
	if err != nil {
		http.Error(w, "Failed to get active IPs", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(activeIPs)
}

// handleUI serves the web management interface
func (s *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(managementUI))
}

// handlePendingDevices returns all pending devices
func (s *Server) handlePendingDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	devices, err := s.db.GetPendingDevices()
	if err != nil {
		http.Error(w, "Failed to get pending devices", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(devices)
}

// handleApproveDevice approves a device
func (s *Server) handleApproveDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	deviceID := strings.TrimPrefix(r.URL.Path, "/api/devices/approve/")

	if err := s.db.ApproveDevice(deviceID, "admin"); err != nil {
		http.Error(w, "Failed to approve device", http.StatusInternalServerError)
		return
	}

	log.Printf("Device approved: %s", deviceID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "success",
	})
}

// handleRejectDevice rejects a device
func (s *Server) handleRejectDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	deviceID := strings.TrimPrefix(r.URL.Path, "/api/devices/reject/")

	if err := s.db.RejectDevice(deviceID); err != nil {
		http.Error(w, "Failed to reject device", http.StatusInternalServerError)
		return
	}

	log.Printf("Device rejected: %s", deviceID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "success",
	})
}

// handleTokens handles token listing and creation
func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		tokens, err := s.db.GetAllTokens()
		if err != nil {
			http.Error(w, "Failed to get tokens", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tokens)
	} else if r.Method == http.MethodPost {
		var req models.TokenCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if req.Name == "" {
			http.Error(w, "Token name is required", http.StatusBadRequest)
			return
		}

		// Generate cryptographically secure random token
		tokenValue, err := crypto.GenerateToken()
		if err != nil {
			log.Printf("Failed to generate token: %v", err)
			http.Error(w, "Failed to generate token", http.StatusInternalServerError)
			return
		}

		// Hash the token
		tokenHash, err := crypto.HashToken(tokenValue)
		if err != nil {
			log.Printf("Failed to hash token: %v", err)
			http.Error(w, "Failed to hash token", http.StatusInternalServerError)
			return
		}

		tokenID := fmt.Sprintf("token-%d", time.Now().UnixNano())

		token := &models.Token{
			ID:        tokenID,
			TokenHash: tokenHash,
			Name:      req.Name,
			Active:    true,
			CreatedAt: time.Now(),
			ExpiresAt: req.ExpiresAt,
		}

		if err := s.db.CreateToken(token); err != nil {
			log.Printf("Failed to create token: %v", err)
			http.Error(w, "Failed to create token", http.StatusInternalServerError)
			return
		}

		log.Printf("Token created: %s (ID: %s)", token.Name, tokenID)

		// Return TokenCreateResponse with full token (only time it's visible)
		// Token format: "tokenID:tokenValue"
		response := models.TokenCreateResponse{
			ID:        token.ID,
			Token:     fmt.Sprintf("%s:%s", tokenID, tokenValue),
			Name:      token.Name,
			Active:    token.Active,
			CreatedAt: token.CreatedAt,
			ExpiresAt: token.ExpiresAt,
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	} else {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleTokenDetail handles operations on individual tokens
func (s *Server) handleTokenDetail(w http.ResponseWriter, r *http.Request) {
	tokenID := strings.TrimPrefix(r.URL.Path, "/api/tokens/")

	if r.Method == http.MethodDelete {
		if err := s.db.DeleteToken(tokenID); err != nil {
			http.Error(w, "Failed to delete token", http.StatusInternalServerError)
			return
		}

		log.Printf("Token deleted: %s", tokenID)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "success",
		})
	} else if r.Method == http.MethodPatch {
		var req struct {
			Active bool `json:"active"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if err := s.db.UpdateToken(tokenID, req.Active); err != nil {
			http.Error(w, "Failed to update token", http.StatusInternalServerError)
			return
		}

		log.Printf("Token updated: %s (active: %v)", tokenID, req.Active)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "success",
		})
	} else {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleIPRanges returns the configured IP ranges
func (s *Server) handleIPRanges(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ranges := s.ipRangeManager.GetRanges()
	configPath := s.ipRangeManager.GetFilePath()

	response := map[string]interface{}{
		"ranges":     ranges,
		"configPath": configPath,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

const managementUI = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>IP Beacon Management</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 0; background: #f5f5f5; }
        .header { background: #2c3e50; color: white; padding: 20px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        .header h1 { margin: 0; }
        .container { max-width: 1400px; margin: 0 auto; padding: 20px; }
        .section { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); margin-bottom: 20px; }
        h2 { color: #333; margin-top: 0; margin-bottom: 15px; display: inline-block; }
        .section-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 15px; }
        table { width: 100%; border-collapse: collapse; }
        th, td { padding: 12px; text-align: left; border-bottom: 1px solid #ddd; }
        th { background: #f8f8f8; font-weight: bold; }
        .badge { display: inline-block; padding: 4px 8px; border-radius: 4px; font-size: 12px; font-weight: bold; }
        .badge.active { background: #d4edda; color: #155724; }
        .badge.inactive { background: #f8d7da; color: #721c24; }
        .badge.pending { background: #fff3cd; color: #856404; }
        .badge.approved { background: #d1ecf1; color: #0c5460; }
        .badge.rejected { background: #f8d7da; color: #721c24; }
        button { padding: 8px 16px; border: none; border-radius: 4px; cursor: pointer; font-size: 14px; margin: 2px; }
        .btn-primary { background: #007bff; color: white; }
        .btn-primary:hover { background: #0056b3; }
        .btn-success { background: #28a745; color: white; }
        .btn-success:hover { background: #218838; }
        .btn-danger { background: #dc3545; color: white; }
        .btn-danger:hover { background: #c82333; }
        .btn-warning { background: #ffc107; color: #212529; }
        .btn-warning:hover { background: #e0a800; }
        .btn-secondary { background: #6c757d; color: white; }
        .btn-secondary:hover { background: #5a6268; }
        code { background: #f4f4f4; padding: 2px 6px; border-radius: 3px; font-family: monospace; font-size: 12px; }
        .empty-state { text-align: center; padding: 40px; color: #6c757d; }
        .modal { display: none; position: fixed; z-index: 1000; left: 0; top: 0; width: 100%; height: 100%; background: rgba(0,0,0,0.5); }
        .modal-content { background: white; margin: 10% auto; padding: 30px; border-radius: 8px; max-width: 500px; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .modal-content h3 { margin-top: 0; }
        .form-group { margin-bottom: 15px; }
        .form-group label { display: block; margin-bottom: 5px; font-weight: bold; }
        .form-group input { width: 100%; padding: 8px; border: 1px solid #ddd; border-radius: 4px; box-sizing: border-box; }
        .token-value { background: #f8f9fa; padding: 10px; border-radius: 4px; margin: 10px 0; font-family: monospace; word-break: break-all; }
        .stats { display: flex; gap: 20px; margin-bottom: 20px; }
        .stat-card { flex: 1; background: #4a90e2; color: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        .stat-card h3 { margin: 0; font-size: 32px; }
        .stat-card p { margin: 5px 0 0 0; opacity: 0.9; }
        .stat-card.purple { background: #8b7ec8; }
        .stat-card.teal { background: #50c9ce; }
        .stat-card.green { background: #5cb85c; }
        .tabs { border-bottom: 2px solid #dee2e6; margin-bottom: 20px; }
        .tab { display: inline-block; padding: 10px 20px; cursor: pointer; border-bottom: 3px solid transparent; margin-bottom: -2px; }
        .tab.active { border-bottom-color: #007bff; color: #007bff; font-weight: bold; }
        .tab-content { display: none; }
        .tab-content.active { display: block; }
    </style>
</head>
<body>
    <div class="header">
        <h1>IP Beacon Management</h1>
    </div>

    <div class="container">
        <div class="stats">
            <div class="stat-card">
                <h3 id="stat-active">0</h3>
                <p>Active IPs</p>
            </div>
            <div class="stat-card purple">
                <h3 id="stat-pending">0</h3>
                <p>Pending Devices</p>
            </div>
            <div class="stat-card teal">
                <h3 id="stat-devices">0</h3>
                <p>Total Devices</p>
            </div>
            <div class="stat-card green">
                <h3 id="stat-tokens">0</h3>
                <p>Active Tokens</p>
            </div>
        </div>

        <div class="section" id="pending-section" style="display:none;">
            <div class="section-header">
                <h2>Pending Registrations</h2>
                <button class="btn-primary" onclick="loadPendingDevices()">Refresh</button>
            </div>
            <table id="pendingTable">
                <thead>
                    <tr>
                        <th>Device Name</th>
                        <th>Device ID</th>
                        <th>Public Key</th>
                        <th>Registered</th>
                        <th>Actions</th>
                    </tr>
                </thead>
                <tbody id="pendingBody"></tbody>
            </table>
        </div>

        <div class="section">
            <div class="tabs">
                <div class="tab active" onclick="switchTab('active-ips')">Active IPs</div>
                <div class="tab" onclick="switchTab('all-devices')">All Devices</div>
                <div class="tab" onclick="switchTab('tokens')">Registration Tokens</div>
                <div class="tab" onclick="switchTab('ip-ranges')">IP Ranges</div>
            </div>

            <div class="tab-content active" id="active-ips-content">
                <div class="section-header">
                    <h2>Active IPs</h2>
                    <button class="btn-primary" onclick="loadActiveIPs()">Refresh</button>
                </div>
                <table id="ipsTable">
                    <thead>
                        <tr>
                            <th>Device</th>
                            <th>IP Address</th>
                            <th>Last Seen</th>
                            <th>Status</th>
                        </tr>
                    </thead>
                    <tbody id="ipsBody"></tbody>
                </table>
            </div>

            <div class="tab-content" id="all-devices-content">
                <div class="section-header">
                    <h2>All Devices</h2>
                    <button class="btn-primary" onclick="loadDevices()">Refresh</button>
                </div>
                <table id="devicesTable">
                    <thead>
                        <tr>
                            <th>Name</th>
                            <th>Device ID</th>
                            <th>Status</th>
                            <th>Public Key</th>
                            <th>Created</th>
                            <th>Actions</th>
                        </tr>
                    </thead>
                    <tbody id="devicesBody"></tbody>
                </table>
            </div>

            <div class="tab-content" id="tokens-content">
                <div class="section-header">
                    <h2>Registration Tokens</h2>
                    <button class="btn-success" onclick="showCreateTokenModal()">Create Token</button>
                </div>
                <table id="tokensTable">
                    <thead>
                        <tr>
                            <th>Name</th>
                            <th>Token</th>
                            <th>Status</th>
                            <th>Created</th>
                            <th>Expires</th>
                            <th>Actions</th>
                        </tr>
                    </thead>
                    <tbody id="tokensBody"></tbody>
                </table>
            </div>

            <div class="tab-content" id="ip-ranges-content">
                <div class="section-header">
                    <h2>Static IP Ranges</h2>
                    <button class="btn-primary" onclick="loadIPRanges()">Refresh</button>
                </div>
                <div id="ip-ranges-info" style="margin-bottom: 20px; padding: 15px; background: #f8f9fa; border-radius: 8px; border-left: 4px solid #3498db;">
                    <strong>Configuration:</strong> <span id="ip-ranges-path"></span>
                    <br><br>
                    IP ranges are configured via JSON file and are read-only in the UI. 
                    These ranges bypass beacon authentication and are checked before beacons.
                    <br><br>
                    <em>To modify ranges, edit the JSON config file and restart the server.</em>
                </div>
                <table id="ipRangesTable">
                    <thead>
                        <tr>
                            <th>Name</th>
                            <th>Range</th>
                            <th>Type</th>
                            <th>IP Count</th>
                        </tr>
                    </thead>
                    <tbody id="ipRangesBody"></tbody>
                </table>
            </div>
        </div>
    </div>

    <div id="createTokenModal" class="modal">
        <div class="modal-content">
            <h3>Create Registration Token</h3>
            <div class="form-group">
                <label>Token Name:</label>
                <input type="text" id="tokenName" placeholder="e.g., Office Devices">
            </div>
            <div class="form-group">
                <label>Expires At (optional):</label>
                <input type="datetime-local" id="tokenExpires">
            </div>
            <div style="display: flex; gap: 10px; justify-content: flex-end;">
                <button class="btn-secondary" onclick="hideCreateTokenModal()">Cancel</button>
                <button class="btn-success" onclick="createToken()">Create</button>
            </div>
        </div>
    </div>

    <div id="showTokenModal" class="modal">
        <div class="modal-content">
            <h3>Token Created Successfully</h3>
            <p>Save this token - it won't be shown again!</p>
            <div class="token-value" id="newTokenValue"></div>
            <button class="btn-primary" onclick="copyToken()">Copy to Clipboard</button>
            <button class="btn-secondary" onclick="hideShowTokenModal()">Close</button>
        </div>
    </div>

    <script>
        var currentTab = 'active-ips';

        function switchTab(tab) {
            currentTab = tab;
            var tabs = document.querySelectorAll('.tab');
            for (var i = 0; i < tabs.length; i++) tabs[i].classList.remove('active');
            var contents = document.querySelectorAll('.tab-content');
            for (var i = 0; i < contents.length; i++) contents[i].classList.remove('active');
            event.target.classList.add('active');
            document.getElementById(tab + '-content').classList.add('active');
            if (tab === 'tokens') loadTokens();
            if (tab === 'ip-ranges') loadIPRanges();
        }

        function formatDate(dateStr) {
            if (!dateStr) return 'Never';
            return new Date(dateStr).toLocaleString();
        }

        function getStatus(lastSeen) {
            var minutes = (Date.now() - new Date(lastSeen)) / 1000 / 60;
            return minutes < 15 ? 'active' : 'inactive';
        }

        async function loadActiveIPs() {
            var response = await fetch('/api/ips');
            var ips = await response.json();
            var tbody = document.getElementById('ipsBody');
            
            if (ips && ips.length) {
                tbody.innerHTML = ips.map(function(ip) {
                    var status = getStatus(ip.last_seen);
                    return '<tr>' +
                        '<td>' + ip.device_name + '</td>' +
                        '<td><code>' + ip.ip + '</code></td>' +
                        '<td>' + formatDate(ip.last_seen) + '</td>' +
                        '<td><span class="badge ' + status + '">' + status + '</span></td>' +
                        '</tr>';
                }).join('');
            } else {
                tbody.innerHTML = '<tr><td colspan="4" class="empty-state">No active IPs</td></tr>';
            }

            document.getElementById('stat-active').textContent = ips ? ips.length : 0;
        }

        async function loadDevices() {
            var response = await fetch('/api/devices');
            var devices = await response.json();
            var tbody = document.getElementById('devicesBody');
            
            if (devices && devices.length) {
                tbody.innerHTML = devices.map(function(device) {
                    return '<tr>' +
                        '<td>' + device.name + '</td>' +
                        '<td><code>' + device.id + '</code></td>' +
                        '<td><span class="badge ' + device.status + '">' + device.status + '</span></td>' +
                        '<td><code style="font-size: 10px;">' + device.public_key.substring(0, 20) + '...</code></td>' +
                        '<td>' + formatDate(device.created_at) + '</td>' +
                        '<td><button class="btn-danger" onclick="deleteDevice(\'' + device.id + '\')">Delete</button></td>' +
                        '</tr>';
                }).join('');
            } else {
                tbody.innerHTML = '<tr><td colspan="6" class="empty-state">No registered devices</td></tr>';
            }

            document.getElementById('stat-devices').textContent = devices ? devices.length : 0;
        }

        async function loadPendingDevices() {
            var response = await fetch('/api/devices/pending');
            var devices = await response.json();
            var tbody = document.getElementById('pendingBody');
            var section = document.getElementById('pending-section');
            
            if (devices && devices.length > 0) {
                section.style.display = 'block';
                tbody.innerHTML = devices.map(function(device) {
                    return '<tr>' +
                        '<td>' + device.name + '</td>' +
                        '<td><code>' + device.id + '</code></td>' +
                        '<td><code style="font-size: 10px;">' + device.public_key.substring(0, 30) + '...</code></td>' +
                        '<td>' + formatDate(device.created_at) + '</td>' +
                        '<td>' +
                            '<button class="btn-success" onclick="approveDevice(\'' + device.id + '\')">Approve</button>' +
                            '<button class="btn-danger" onclick="rejectDevice(\'' + device.id + '\')">Reject</button>' +
                        '</td>' +
                        '</tr>';
                }).join('');
            } else {
                section.style.display = 'none';
            }

            document.getElementById('stat-pending').textContent = devices ? devices.length : 0;
        }

        async function approveDevice(deviceId) {
            if (!confirm('Approve this device?')) return;
            await fetch('/api/devices/approve/' + deviceId, { method: 'POST' });
            loadPendingDevices();
            loadDevices();
            loadActiveIPs();
        }

        async function rejectDevice(deviceId) {
            if (!confirm('Reject this device?')) return;
            await fetch('/api/devices/reject/' + deviceId, { method: 'POST' });
            loadPendingDevices();
            loadDevices();
        }

        async function deleteDevice(deviceId) {
            if (!confirm('Are you sure you want to delete this device?')) return;
            await fetch('/api/devices/' + deviceId, { method: 'DELETE' });
            loadDevices();
            loadPendingDevices();
            loadActiveIPs();
        }

        async function loadTokens() {
            var response = await fetch('/api/tokens');
            var tokens = await response.json();
            var tbody = document.getElementById('tokensBody');
            
            if (tokens && tokens.length) {
                tbody.innerHTML = tokens.map(function(token) {
                    var isExpired = token.expires_at && new Date(token.expires_at) < new Date();
                    var status = token.active && !isExpired ? 'active' : 'inactive';
                    var btnClass = token.active ? 'warning' : 'success';
                    var btnText = token.active ? 'Deactivate' : 'Activate';
                    return '<tr>' +
                        '<td>' + token.name + '</td>' +
                        '<td><em style="color: #888;">Hidden (shown only once at creation)</em></td>' +
                        '<td><span class="badge ' + status + '">' + status + '</span></td>' +
                        '<td>' + formatDate(token.created_at) + '</td>' +
                        '<td>' + formatDate(token.expires_at) + '</td>' +
                        '<td>' +
                            '<button class="btn-' + btnClass + '" onclick="toggleToken(\'' + token.id + '\', ' + !token.active + ')">' + btnText + '</button>' +
                            '<button class="btn-danger" onclick="deleteToken(\'' + token.id + '\')">Delete</button>' +
                        '</td>' +
                        '</tr>';
                }).join('');
            } else {
                tbody.innerHTML = '<tr><td colspan="6" class="empty-state">No tokens created</td></tr>';
            }

            var activeTokens = tokens ? tokens.filter(function(t) { 
                return t.active && (!t.expires_at || new Date(t.expires_at) > new Date()); 
            }).length : 0;
            document.getElementById('stat-tokens').textContent = activeTokens;
        }

        function showCreateTokenModal() {
            document.getElementById('createTokenModal').style.display = 'block';
        }

        function hideCreateTokenModal() {
            document.getElementById('createTokenModal').style.display = 'none';
            document.getElementById('tokenName').value = '';
            document.getElementById('tokenExpires').value = '';
        }

        async function createToken() {
            var name = document.getElementById('tokenName').value;
            if (!name) {
                alert('Please enter a token name');
                return;
            }

            var expiresValue = document.getElementById('tokenExpires').value;
            var body = { name: name };
            if (expiresValue) {
                body.expires_at = new Date(expiresValue).toISOString();
            }

            var response = await fetch('/api/tokens', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body)
            });

            var token = await response.json();
            hideCreateTokenModal();
            
            document.getElementById('newTokenValue').textContent = token.token;
            document.getElementById('showTokenModal').style.display = 'block';
            
            loadTokens();
        }

        function hideShowTokenModal() {
            document.getElementById('showTokenModal').style.display = 'none';
        }

        function copyToken() {
            var token = document.getElementById('newTokenValue').textContent;
            navigator.clipboard.writeText(token);
            alert('Token copied to clipboard!');
        }

        async function toggleToken(tokenId, active) {
            await fetch('/api/tokens/' + tokenId, {
                method: 'PATCH',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ active: active })
            });
            loadTokens();
        }

        async function deleteToken(tokenId) {
            if (!confirm('Are you sure you want to delete this token?')) return;
            await fetch('/api/tokens/' + tokenId, { method: 'DELETE' });
            loadTokens();
        }

        async function loadIPRanges() {
            var response = await fetch('/api/ip-ranges');
            var data = await response.json();
            var tbody = document.getElementById('ipRangesBody');
            
            // Update config path display
            var pathDisplay = data.configPath ? data.configPath : 'Not configured';
            document.getElementById('ip-ranges-path').textContent = pathDisplay;
            
            if (data.ranges && data.ranges.length) {
                tbody.innerHTML = data.ranges.map(function(range) {
                    return '<tr>' +
                        '<td><strong>' + range.name + '</strong></td>' +
                        '<td><code style="background: #f5f5f5; padding: 4px 8px; border-radius: 4px;">' + range.range + '</code></td>' +
                        '<td><span class="badge active">' + range.type + '</span></td>' +
                        '<td>' + formatNumber(range.ip_count) + '</td>' +
                        '</tr>';
                }).join('');
            } else {
                tbody.innerHTML = '<tr><td colspan="4" class="empty-state">No IP ranges configured</td></tr>';
            }
        }

        function formatNumber(num) {
            if (num >= 1000000000) return (num / 1000000000).toFixed(2) + 'B';
            if (num >= 1000000) return (num / 1000000).toFixed(2) + 'M';
            if (num >= 1000) return (num / 1000).toFixed(2) + 'K';
            return num.toString();
        }

        loadActiveIPs();
        loadDevices();
        loadPendingDevices();
        loadTokens();
        loadIPRanges();
        
        setInterval(function() {
            loadActiveIPs();
            loadPendingDevices();
            if (currentTab === 'all-devices') loadDevices();
            if (currentTab === 'tokens') loadTokens();
            if (currentTab === 'ip-ranges') loadIPRanges();
        }, 30000);
    </script>
</body>
</html>
`
