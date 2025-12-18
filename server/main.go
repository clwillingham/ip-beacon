package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/clwillingham/ip-beacon/shared/crypto"
	"github.com/clwillingham/ip-beacon/shared/models"
)

type Server struct {
	db                *Database
	expirationMinutes int
}

func main() {
	dbPath := flag.String("db", "ip-beacon.db", "Path to SQLite database")
	port := flag.String("port", "8080", "Port to listen on")
	expiration := flag.Int("expiration", 15, "IP expiration time in minutes (default 15)")
	flag.Parse()

	// Initialize database
	db, err := NewDatabase(*dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	server := &Server{
		db:                db,
		expirationMinutes: *expiration,
	}

	// Start cleanup goroutine
	go server.cleanupLoop()

	// Setup HTTP routes
	http.HandleFunc("/api/register", server.handleRegister)
	http.HandleFunc("/api/report", server.handleReport)
	http.HandleFunc("/api/check", server.handleCheck)
	http.HandleFunc("/api/devices", server.handleDevices)
	http.HandleFunc("/api/devices/", server.handleDeviceDetail)
	http.HandleFunc("/api/ips", server.handleActiveIPs)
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

// handleRegister handles device registration (admin only, manual process)
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req models.RegistrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate required fields
	if req.DeviceID == "" || req.PublicKey == "" || req.Name == "" {
		http.Error(w, "Missing required fields", http.StatusBadRequest)
		return
	}

	// Create device
	device := &models.Device{
		ID:        req.DeviceID,
		PublicKey: req.PublicKey,
		Name:      req.Name,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := s.db.AddDevice(device); err != nil {
		log.Printf("Failed to register device: %v", err)
		http.Error(w, "Failed to register device", http.StatusInternalServerError)
		return
	}

	log.Printf("Device registered: %s (%s)", device.Name, device.ID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": "Device registered successfully",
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

	// Get device to verify signature
	device, err := s.db.GetDevice(report.DeviceID)
	if err != nil {
		http.Error(w, "Device not found", http.StatusNotFound)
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

const managementUI = `<!DOCTYPE html>
<html>
<head>
    <title>IP Beacon Management</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background: #f5f5f5; }
        .container { max-width: 1200px; margin: 0 auto; background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        h2 { color: #555; margin-top: 30px; }
        table { width: 100%; border-collapse: collapse; margin-top: 10px; }
        th, td { padding: 12px; text-align: left; border-bottom: 1px solid #ddd; }
        th { background: #f8f8f8; font-weight: bold; }
        .status { display: inline-block; padding: 4px 8px; border-radius: 4px; font-size: 12px; }
        .status.active { background: #d4edda; color: #155724; }
        .status.inactive { background: #f8d7da; color: #721c24; }
        button { padding: 6px 12px; border: none; border-radius: 4px; cursor: pointer; }
        .btn-delete { background: #dc3545; color: white; }
        .btn-delete:hover { background: #c82333; }
        .refresh { background: #007bff; color: white; margin-bottom: 10px; }
        .refresh:hover { background: #0056b3; }
        code { background: #f4f4f4; padding: 2px 6px; border-radius: 3px; font-family: monospace; }
    </style>
</head>
<body>
    <div class="container">
        <h1>IP Beacon Management</h1>
        
        <h2>Active IPs <button class="refresh" onclick="loadActiveIPs()">Refresh</button></h2>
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

        <h2>Registered Devices <button class="refresh" onclick="loadDevices()">Refresh</button></h2>
        <table id="devicesTable">
            <thead>
                <tr>
                    <th>Name</th>
                    <th>Device ID</th>
                    <th>Public Key</th>
                    <th>Created</th>
                    <th>Actions</th>
                </tr>
            </thead>
            <tbody id="devicesBody"></tbody>
        </table>
    </div>

    <script>
        function formatDate(dateStr) {
            const date = new Date(dateStr);
            return date.toLocaleString();
        }

        function getStatus(lastSeen) {
            const minutes = (Date.now() - new Date(lastSeen)) / 1000 / 60;
            return minutes < 15 ? 'active' : 'inactive';
        }

        async function loadActiveIPs() {
            const response = await fetch('/api/ips');
            const ips = await response.json();
            const tbody = document.getElementById('ipsBody');
            
            tbody.innerHTML = (ips && ips.length) ? ips.map(ip => {
                const status = getStatus(ip.last_seen);
                return '<tr>' +
                    '<td>' + ip.device_name + '</td>' +
                    '<td><code>' + ip.ip + '</code></td>' +
                    '<td>' + formatDate(ip.last_seen) + '</td>' +
                    '<td><span class="status ' + status + '">' + status + '</span></td>' +
                    '</tr>';
            }).join('') : '<tr><td colspan="4">No active IPs</td></tr>';
        }

        async function loadDevices() {
            const response = await fetch('/api/devices');
            const devices = await response.json();
            const tbody = document.getElementById('devicesBody');
            
            tbody.innerHTML = (devices && devices.length) ? devices.map(device => 
                '<tr>' +
                '<td>' + device.name + '</td>' +
                '<td><code>' + device.id + '</code></td>' +
                '<td><code style="font-size: 10px;">' + device.public_key.substring(0, 20) + '...</code></td>' +
                '<td>' + formatDate(device.created_at) + '</td>' +
                '<td><button class="btn-delete" onclick="deleteDevice(\'' + device.id + '\')">Delete</button></td>' +
                '</tr>'
            ).join('') : '<tr><td colspan="5">No registered devices</td></tr>';
        }

        async function deleteDevice(deviceId) {
            if (!confirm('Are you sure you want to delete this device?')) return;
            
            await fetch('/api/devices/' + deviceId, { method: 'DELETE' });
            loadDevices();
            loadActiveIPs();
        }

        // Load data on page load
        loadActiveIPs();
        loadDevices();
        
        // Auto-refresh every 30 seconds
        setInterval(() => {
            loadActiveIPs();
            loadDevices();
        }, 30000);
    </script>
</body>
</html>`
