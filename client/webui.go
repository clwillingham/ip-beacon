package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/clwillingham/ip-beacon/shared/crypto"
	"github.com/clwillingham/ip-beacon/shared/models"
)

// WebUI handles the client web interface
type WebUI struct {
	config        *Config
	keyPair       *crypto.KeyPair
	port          int
	configured    bool
	csrfToken     string
	csrfMu        sync.RWMutex
	rateLimiter   *setupRateLimiter
	statusTracker *StatusTracker
	setupComplete chan *ClientSetup // Signal when setup is complete
}

// ClientSetup contains configuration after successful setup
type ClientSetup struct {
	Config  *Config
	KeyPair *crypto.KeyPair
}

// setupRateLimiter tracks setup attempts
type setupRateLimiter struct {
	attempts []time.Time
	mu       sync.RWMutex
}

// StatusTracker tracks client connection status
type StatusTracker struct {
	LastReport         time.Time
	LastReportIP       string
	RegistrationStatus string
	Error              string
	mu                 sync.RWMutex
}

// NewWebUI creates a new web UI instance
func NewWebUI(port int, statusTracker *StatusTracker) *WebUI {
	return &WebUI{
		port:          port,
		configured:    false,
		rateLimiter:   &setupRateLimiter{attempts: []time.Time{}},
		statusTracker: statusTracker,
		setupComplete: make(chan *ClientSetup, 1),
	}
}

// generateCSRFToken generates a random CSRF token
func (w *WebUI) generateCSRFToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

// checkRateLimit checks if setup attempts are rate limited
func (srl *setupRateLimiter) allow() bool {
	srl.mu.Lock()
	defer srl.mu.Unlock()

	now := time.Now()
	windowStart := now.Add(-15 * time.Minute)

	// Clean up old attempts
	validAttempts := []time.Time{}
	for _, t := range srl.attempts {
		if t.After(windowStart) {
			validAttempts = append(validAttempts, t)
		}
	}
	srl.attempts = validAttempts

	// Check if limit exceeded (5 attempts per 15 minutes)
	if len(validAttempts) >= 5 {
		return false
	}

	// Record this attempt
	srl.attempts = append(validAttempts, now)
	return true
}

// Start starts the web UI server
func (w *WebUI) Start() error {
	// Check if already configured
	configPath := getConfigDir()
	if _, err := os.Stat(filepath.Join(configPath, defaultConfigFile)); err == nil {
		w.configured = true
		log.Printf("Client already configured, starting status dashboard on port %d", w.port)
	} else {
		log.Printf("Client not configured, starting setup interface on http://localhost:%d", w.port)
	}

	http.HandleFunc("/", w.handleIndex)
	http.HandleFunc("/setup", w.handleSetup)
	http.HandleFunc("/api/status", w.handleStatus)
	http.HandleFunc("/api/reconfigure", w.handleReconfigure)

	addr := fmt.Sprintf("localhost:%d", w.port)
	log.Printf("Web UI available at http://%s", addr)
	return http.ListenAndServe(addr, nil)
}

// handleIndex serves the main page (setup or status based on configuration)
func (w *WebUI) handleIndex(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(rw, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if w.configured {
		w.serveStatusPage(rw, r)
	} else {
		w.serveSetupPage(rw, r)
	}
}

// serveSetupPage serves the setup form
func (w *WebUI) serveSetupPage(rw http.ResponseWriter, r *http.Request) {
	// Generate new CSRF token
	w.csrfMu.Lock()
	w.csrfToken = w.generateCSRFToken()
	w.csrfMu.Unlock()

	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "my-device"
	}

	homeDir, _ := os.UserHomeDir()
	defaultPath := filepath.Join(homeDir, defaultConfigDir)

	data := struct {
		CSRFToken   string
		Hostname    string
		DefaultPath string
	}{
		CSRFToken:   w.csrfToken,
		Hostname:    hostname,
		DefaultPath: defaultPath,
	}

	tmpl := template.Must(template.New("setup").Parse(setupPageTemplate))
	tmpl.Execute(rw, data)
}

// serveStatusPage serves the status dashboard
func (w *WebUI) serveStatusPage(rw http.ResponseWriter, r *http.Request) {
	tmpl := template.Must(template.New("status").Parse(statusPageTemplate))
	tmpl.Execute(rw, nil)
}

// handleSetup processes the setup form submission
func (w *WebUI) handleSetup(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(rw, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Check rate limit
	if !w.rateLimiter.allow() {
		http.Error(rw, "Too many setup attempts. Please wait 15 minutes.", http.StatusTooManyRequests)
		return
	}

	// Verify CSRF token
	csrfToken := r.FormValue("csrf_token")
	w.csrfMu.RLock()
	expectedToken := w.csrfToken
	w.csrfMu.RUnlock()

	if csrfToken != expectedToken {
		http.Error(rw, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	// Parse form
	serverURL := r.FormValue("server_url")
	token := r.FormValue("token")
	deviceName := r.FormValue("device_name")
	configPath := r.FormValue("config_path")
	intervalStr := r.FormValue("interval")

	// Validate inputs
	if serverURL == "" || token == "" || deviceName == "" {
		http.Error(rw, "Missing required fields", http.StatusBadRequest)
		return
	}

	interval := 5 // default
	if intervalStr != "" {
		fmt.Sscanf(intervalStr, "%d", &interval)
	}

	if configPath == "" {
		homeDir, _ := os.UserHomeDir()
		configPath = filepath.Join(homeDir, defaultConfigDir)
	}

	// Create config directory
	if err := os.MkdirAll(configPath, 0700); err != nil {
		log.Printf("Failed to create config directory: %v", err)
		http.Error(rw, "Failed to create config directory", http.StatusInternalServerError)
		return
	}

	// Generate keypair
	keyPair, err := crypto.GenerateKeyPair()
	if err != nil {
		log.Printf("Failed to generate keypair: %v", err)
		http.Error(rw, "Failed to generate keypair", http.StatusInternalServerError)
		return
	}

	// Save keys
	keysPath := filepath.Join(configPath, defaultKeyFile)
	if err := crypto.SaveKeyPair(keyPair, keysPath); err != nil {
		log.Printf("Failed to save keypair: %v", err)
		http.Error(rw, "Failed to save keypair", http.StatusInternalServerError)
		return
	}

	// Generate device ID
	deviceID := generateDeviceID()

	// Create config
	config := &Config{
		ServerURL:  serverURL,
		DeviceID:   deviceID,
		DeviceName: deviceName,
		Interval:   interval,
		WebUIPort:  w.port,
		ConfigPath: configPath,
	}

	// Save config
	configFilePath := filepath.Join(configPath, defaultConfigFile)
	configData, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		log.Printf("Failed to marshal config: %v", err)
		http.Error(rw, "Failed to create config", http.StatusInternalServerError)
		return
	}

	if err := os.WriteFile(configFilePath, configData, 0600); err != nil {
		log.Printf("Failed to write config: %v", err)
		http.Error(rw, "Failed to write config", http.StatusInternalServerError)
		return
	}

	// Send registration request
	regReq := models.RegistrationRequest{
		DeviceID:  deviceID,
		PublicKey: crypto.PublicKeyToString(keyPair.PublicKey),
		Name:      deviceName,
		Token:     token,
	}

	regData, err := json.Marshal(regReq)
	if err != nil {
		log.Printf("Failed to marshal registration request: %v", err)
		http.Error(rw, "Failed to prepare registration", http.StatusInternalServerError)
		return
	}

	resp, err := http.Post(serverURL+"/api/register", "application/json", bytes.NewBuffer(regData))
	if err != nil {
		log.Printf("Failed to send registration request: %v", err)
		http.Error(rw, fmt.Sprintf("Failed to connect to server: %v", err), http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		log.Printf("Registration failed: %s - %s", resp.Status, string(body))
		// Clean up config files on failure
		os.Remove(configFilePath)
		os.Remove(keysPath)
		http.Error(rw, fmt.Sprintf("Registration failed: %s", string(body)), resp.StatusCode)
		return
	}

	var regResp map[string]interface{}
	json.Unmarshal(body, &regResp)

	log.Printf("Device registered successfully: %s (%s)", deviceName, deviceID)

	// Mark as configured
	w.configured = true
	w.config = config
	w.keyPair = keyPair

	// Update status
	w.statusTracker.mu.Lock()
	w.statusTracker.RegistrationStatus = "approved"
	w.statusTracker.mu.Unlock()

	// Signal setup completion to main goroutine
	select {
	case w.setupComplete <- &ClientSetup{Config: config, KeyPair: keyPair}:
	default:
		// Channel already has a value or nobody is listening
	}

	// Return success
	rw.Header().Set("Content-Type", "application/json")
	json.NewEncoder(rw).Encode(map[string]interface{}{
		"status":  "success",
		"message": "Device configured and registered successfully. Starting IP reporting...",
	})
}

// handleStatus returns current client status
func (w *WebUI) handleStatus(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(rw, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !w.configured {
		http.Error(rw, "Not configured", http.StatusNotFound)
		return
	}

	w.statusTracker.mu.RLock()
	lastReport := w.statusTracker.LastReport
	lastReportIP := w.statusTracker.LastReportIP
	regStatus := w.statusTracker.RegistrationStatus
	errMsg := w.statusTracker.Error
	w.statusTracker.mu.RUnlock()

	// Check if connected (last report within 2x interval)
	connected := false
	if !lastReport.IsZero() && time.Since(lastReport) < time.Duration(w.config.Interval*2)*time.Minute {
		connected = true
	}

	status := map[string]interface{}{
		"connected":           connected,
		"last_report":         lastReport,
		"last_report_ip":      lastReportIP,
		"device_id":           w.config.DeviceID,
		"device_name":         w.config.DeviceName,
		"server_url":          w.config.ServerURL,
		"interval_minutes":    w.config.Interval,
		"registration_status": regStatus,
		"error":               errMsg,
	}

	rw.Header().Set("Content-Type", "application/json")
	json.NewEncoder(rw).Encode(status)
}

// handleReconfigure resets the configuration
func (w *WebUI) handleReconfigure(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(rw, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !w.configured {
		http.Error(rw, "Not configured", http.StatusNotFound)
		return
	}

	// Remove config files
	configPath := w.config.ConfigPath
	if configPath == "" {
		homeDir, _ := os.UserHomeDir()
		configPath = filepath.Join(homeDir, defaultConfigDir)
	}

	os.Remove(filepath.Join(configPath, defaultConfigFile))
	os.Remove(filepath.Join(configPath, defaultKeyFile))

	log.Println("Configuration reset, exiting...")

	rw.Header().Set("Content-Type", "application/json")
	json.NewEncoder(rw).Encode(map[string]interface{}{
		"status":  "success",
		"message": "Configuration reset. Exiting client, please restart to reconfigure.",
	})

	// Exit the program after a short delay to ensure response is sent
	go func() {
		time.Sleep(500 * time.Millisecond)
		os.Exit(0)
	}()
}

const setupPageTemplate = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>IP Beacon Client Setup</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body { 
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            display: flex;
            align-items: center;
            justify-content: center;
            padding: 20px;
        }
        .container {
            background: white;
            border-radius: 12px;
            box-shadow: 0 20px 60px rgba(0,0,0,0.3);
            max-width: 500px;
            width: 100%;
            padding: 40px;
        }
        h1 { 
            color: #333;
            margin-bottom: 10px;
            font-size: 28px;
        }
        .subtitle {
            color: #666;
            margin-bottom: 30px;
            font-size: 14px;
        }
        .form-group {
            margin-bottom: 20px;
        }
        label {
            display: block;
            margin-bottom: 8px;
            color: #444;
            font-weight: 500;
            font-size: 14px;
        }
        input[type="text"],
        input[type="password"],
        input[type="number"] {
            width: 100%;
            padding: 12px;
            border: 2px solid #e0e0e0;
            border-radius: 6px;
            font-size: 14px;
            transition: border-color 0.3s;
        }
        input:focus {
            outline: none;
            border-color: #667eea;
        }
        .help-text {
            font-size: 12px;
            color: #888;
            margin-top: 5px;
        }
        button {
            width: 100%;
            padding: 14px;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            color: white;
            border: none;
            border-radius: 6px;
            font-size: 16px;
            font-weight: 600;
            cursor: pointer;
            transition: transform 0.2s;
        }
        button:hover {
            transform: translateY(-2px);
        }
        button:disabled {
            opacity: 0.6;
            cursor: not-allowed;
        }
        .error {
            background: #fee;
            border: 1px solid #fcc;
            color: #c33;
            padding: 12px;
            border-radius: 6px;
            margin-bottom: 20px;
            font-size: 14px;
            display: none;
        }
        .loading {
            text-align: center;
            padding: 20px;
            display: none;
        }
        .spinner {
            border: 3px solid #f3f3f3;
            border-top: 3px solid #667eea;
            border-radius: 50%;
            width: 40px;
            height: 40px;
            animation: spin 1s linear infinite;
            margin: 0 auto;
        }
        @keyframes spin {
            0% { transform: rotate(0deg); }
            100% { transform: rotate(360deg); }
        }
    </style>
</head>
<body>
    <div class="container">
        <h1>🔵 IP Beacon Setup</h1>
        <p class="subtitle">Configure your IP beacon client</p>
        
        <div id="error" class="error"></div>
        <div id="loading" class="loading">
            <div class="spinner"></div>
            <p style="margin-top: 10px;">Setting up your client...</p>
        </div>
        
        <form id="setupForm" onsubmit="submitSetup(event)">
            <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
            
            <div class="form-group">
                <label for="server_url">Server URL *</label>
                <input type="text" id="server_url" name="server_url" 
                       placeholder="https://beacon.example.com" required>
                <div class="help-text">The URL of your IP Beacon server</div>
            </div>
            
            <div class="form-group">
                <label for="token">Registration Token *</label>
                <input type="password" id="token" name="token" 
                       placeholder="token-123:abc..." required>
                <div class="help-text">Token generated from the server (shown only once)</div>
            </div>
            
            <div class="form-group">
                <label for="device_name">Device Name *</label>
                <input type="text" id="device_name" name="device_name" 
                       value="{{.Hostname}}" required>
                <div class="help-text">A friendly name for this device</div>
            </div>
            
            <div class="form-group">
                <label for="config_path">Config Directory</label>
                <input type="text" id="config_path" name="config_path" 
                       value="{{.DefaultPath}}" placeholder="{{.DefaultPath}}">
                <div class="help-text">Where to store configuration files</div>
            </div>
            
            <div class="form-group">
                <label for="interval">Report Interval (minutes)</label>
                <input type="number" id="interval" name="interval" 
                       value="5" min="1" max="60">
                <div class="help-text">How often to report IP address</div>
            </div>
            
            <button type="submit" id="submitBtn">Setup Client</button>
        </form>
    </div>
    
    <script>
        async function submitSetup(e) {
            e.preventDefault();
            
            const form = document.getElementById('setupForm');
            const submitBtn = document.getElementById('submitBtn');
            const error = document.getElementById('error');
            const loading = document.getElementById('loading');
            
            // Hide error, show loading
            error.style.display = 'none';
            loading.style.display = 'block';
            form.style.display = 'none';
            submitBtn.disabled = true;
            
            try {
                const formData = new FormData(form);
                const response = await fetch('/setup', {
                    method: 'POST',
                    body: formData
                });
                
                const result = await response.json();
                
                if (response.ok) {
                    // Success! Redirect to status page
                    window.location.href = '/';
                } else {
                    throw new Error(result.message || 'Setup failed');
                }
            } catch (err) {
                error.textContent = 'Error: ' + err.message;
                error.style.display = 'block';
                loading.style.display = 'none';
                form.style.display = 'block';
                submitBtn.disabled = false;
            }
        }
    </script>
</body>
</html>
`

const statusPageTemplate = `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>IP Beacon Status</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body { 
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            padding: 20px;
        }
        .container {
            max-width: 800px;
            margin: 0 auto;
        }
        .header {
            background: white;
            border-radius: 12px;
            padding: 30px;
            margin-bottom: 20px;
            box-shadow: 0 10px 30px rgba(0,0,0,0.2);
        }
        h1 {
            color: #333;
            font-size: 28px;
            margin-bottom: 5px;
        }
        .subtitle {
            color: #666;
            font-size: 14px;
        }
        .status-card {
            background: white;
            border-radius: 12px;
            padding: 25px;
            margin-bottom: 20px;
            box-shadow: 0 10px 30px rgba(0,0,0,0.2);
        }
        .status-indicator {
            display: inline-flex;
            align-items: center;
            padding: 8px 16px;
            border-radius: 20px;
            font-size: 14px;
            font-weight: 600;
            margin-bottom: 20px;
        }
        .status-connected {
            background: #d4edda;
            color: #155724;
        }
        .status-disconnected {
            background: #f8d7da;
            color: #721c24;
        }
        .status-indicator::before {
            content: '';
            width: 8px;
            height: 8px;
            border-radius: 50%;
            margin-right: 8px;
        }
        .status-connected::before {
            background: #28a745;
            animation: pulse 2s infinite;
        }
        .status-disconnected::before {
            background: #dc3545;
        }
        @keyframes pulse {
            0%, 100% { opacity: 1; }
            50% { opacity: 0.5; }
        }
        .info-grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
            gap: 15px;
        }
        .info-item {
            padding: 15px;
            background: #f8f9fa;
            border-radius: 8px;
        }
        .info-label {
            font-size: 12px;
            color: #666;
            text-transform: uppercase;
            margin-bottom: 5px;
            font-weight: 600;
        }
        .info-value {
            font-size: 16px;
            color: #333;
            font-weight: 500;
            word-break: break-all;
        }
        .actions {
            display: flex;
            gap: 10px;
            margin-top: 20px;
        }
        button {
            padding: 10px 20px;
            border: none;
            border-radius: 6px;
            font-size: 14px;
            font-weight: 600;
            cursor: pointer;
            transition: all 0.2s;
        }
        .btn-primary {
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            color: white;
        }
        .btn-danger {
            background: #dc3545;
            color: white;
        }
        button:hover {
            transform: translateY(-2px);
            box-shadow: 0 4px 12px rgba(0,0,0,0.15);
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>🔵 IP Beacon Status</h1>
            <p class="subtitle">Client monitoring dashboard</p>
        </div>
        
        <div class="status-card">
            <div id="statusIndicator" class="status-indicator status-disconnected">
                Checking status...
            </div>
            
            <div class="info-grid">
                <div class="info-item">
                    <div class="info-label">Device Name</div>
                    <div class="info-value" id="deviceName">-</div>
                </div>
                <div class="info-item">
                    <div class="info-label">Device ID</div>
                    <div class="info-value" id="deviceId">-</div>
                </div>
                <div class="info-item">
                    <div class="info-label">Server URL</div>
                    <div class="info-value" id="serverUrl">-</div>
                </div>
                <div class="info-item">
                    <div class="info-label">Current IP</div>
                    <div class="info-value" id="currentIp">-</div>
                </div>
                <div class="info-item">
                    <div class="info-label">Last Report</div>
                    <div class="info-value" id="lastReport">-</div>
                </div>
                <div class="info-item">
                    <div class="info-label">Report Interval</div>
                    <div class="info-value" id="interval">-</div>
                </div>
                <div class="info-item">
                    <div class="info-label">Registration</div>
                    <div class="info-value" id="regStatus">-</div>
                </div>
            </div>
            
            <div class="actions">
                <button class="btn-primary" onclick="refreshStatus()">Refresh</button>
                <button class="btn-danger" onclick="reconfigure()">Reconfigure</button>
            </div>
        </div>
    </div>
    
    <script>
        let autoRefresh;
        
        async function loadStatus() {
            try {
                const response = await fetch('/api/status');
                const status = await response.json();
                
                // Update status indicator
                const indicator = document.getElementById('statusIndicator');
                if (status.connected) {
                    indicator.className = 'status-indicator status-connected';
                    indicator.textContent = '✓ Connected';
                } else {
                    indicator.className = 'status-indicator status-disconnected';
                    indicator.textContent = '✗ Disconnected';
                }
                
                // Update info
                document.getElementById('deviceName').textContent = status.device_name || '-';
                document.getElementById('deviceId').textContent = status.device_id || '-';
                document.getElementById('serverUrl').textContent = status.server_url || '-';
                document.getElementById('currentIp').textContent = status.last_report_ip || '-';
                document.getElementById('interval').textContent = status.interval_minutes + ' minutes';
                document.getElementById('regStatus').textContent = status.registration_status || '-';
                
                // Format last report time
                if (status.last_report && status.last_report !== '0001-01-01T00:00:00Z') {
                    const date = new Date(status.last_report);
                    document.getElementById('lastReport').textContent = date.toLocaleString();
                } else {
                    document.getElementById('lastReport').textContent = 'Never';
                }
                
            } catch (err) {
                console.error('Failed to load status:', err);
            }
        }
        
        function refreshStatus() {
            loadStatus();
        }
        
        async function reconfigure() {
            if (!confirm('This will delete your configuration and require you to set up again. Continue?')) {
                return;
            }
            
            try {
                const response = await fetch('/api/reconfigure', { method: 'POST' });
                const result = await response.json();
                alert(result.message);
                window.location.reload();
            } catch (err) {
                alert('Failed to reconfigure: ' + err.message);
            }
        }
        
        // Load status on page load
        loadStatus();
        
        // Auto-refresh every 30 seconds
        autoRefresh = setInterval(loadStatus, 30000);
    </script>
</body>
</html>
`
