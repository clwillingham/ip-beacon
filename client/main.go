package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/clwillingham/ip-beacon/shared/crypto"
	"github.com/clwillingham/ip-beacon/shared/models"
)

const (
	defaultConfigDir  = ".ip-beacon"
	defaultKeyFile    = "keys.json"
	defaultConfigFile = "config.json"
)

type Config struct {
	ServerURL  string `json:"server_url"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Interval   int    `json:"interval_minutes"`
	WebUIPort  int    `json:"webui_port,omitempty"`
	ConfigPath string `json:"config_path,omitempty"`
}

type Client struct {
	config        *Config
	keyPair       *crypto.KeyPair
	statusTracker *StatusTracker
}

func main() {
	configPath := flag.String("config", "", "Path to config directory (default: ~/.ip-beacon)")
	webuiPort := flag.Int("webui-port", 8081, "Web UI port (default: 8081)")
	flag.Parse()

	if *configPath == "" {
		*configPath = getConfigDir()
	}

	// Initialize status tracker
	statusTracker := &StatusTracker{
		RegistrationStatus: "unknown",
	}

	// Check if client is configured
	configFile := filepath.Join(*configPath, defaultConfigFile)
	var client *Client
	var webUI *WebUI

	if _, err := os.Stat(configFile); os.IsNotExist(err) {
		// Not configured - start web UI for setup
		log.Printf("Client not configured. Starting web setup interface...")
		log.Printf("Visit http://localhost:%d to configure", *webuiPort)
		webUI = NewWebUI(*webuiPort, statusTracker)

		// Start web UI in background
		go func() {
			if err := webUI.Start(); err != nil {
				log.Fatalf("Failed to start web UI: %v", err)
			}
		}()

		// Wait for setup to complete
		log.Println("Waiting for setup to complete...")
		setup := <-webUI.setupComplete
		log.Println("Setup completed successfully!")

		// Create client from setup data
		client = &Client{
			config:        setup.Config,
			keyPair:       setup.KeyPair,
			statusTracker: statusTracker,
		}
	} else {
		// Load existing configuration
		var err error
		client, err = loadClient(*configPath, statusTracker)
		if err != nil {
			log.Fatalf("Failed to load client: %v", err)
		}
	}

	// Override web UI port if specified
	if *webuiPort != 8081 {
		client.config.WebUIPort = *webuiPort
	} else if client.config.WebUIPort == 0 {
		client.config.WebUIPort = 8081
	}

	log.Printf("IP Beacon Client started")
	log.Printf("Device: %s (%s)", client.config.DeviceName, client.config.DeviceID)
	log.Printf("Server: %s", client.config.ServerURL)
	log.Printf("Reporting interval: %d minutes", client.config.Interval)
	log.Printf("Web UI available at http://localhost:%d", client.config.WebUIPort)

	// Start web UI in background if not already started
	if webUI == nil {
		webUI = NewWebUI(client.config.WebUIPort, statusTracker)
	}
	webUI.configured = true
	webUI.config = client.config
	webUI.keyPair = client.keyPair

	if _, err := os.Stat(configFile); err == nil {
		// Only start web UI if we loaded from existing config (not from setup)
		go func() {
			if err := webUI.Start(); err != nil {
				log.Printf("Web UI error: %v", err)
			}
		}()
	}

	// Initial report
	if err := client.reportIP(); err != nil {
		log.Printf("Failed to report IP: %v", err)
		statusTracker.mu.Lock()
		statusTracker.Error = err.Error()
		statusTracker.mu.Unlock()
	}

	// Setup reporting loop
	ticker := time.NewTicker(time.Duration(client.config.Interval) * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		if err := client.reportIP(); err != nil {
			log.Printf("Failed to report IP: %v", err)
			statusTracker.mu.Lock()
			statusTracker.Error = err.Error()
			statusTracker.mu.Unlock()
		}
	}
}

func getConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatalf("Failed to get home directory: %v", err)
	}
	return filepath.Join(home, defaultConfigDir)
}

func loadClient(configPath string, statusTracker *StatusTracker) (*Client, error) {
	// Load config
	configFile := filepath.Join(configPath, defaultConfigFile)
	configData, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}

	var config Config
	if err := json.Unmarshal(configData, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// Store config path if not set
	if config.ConfigPath == "" {
		config.ConfigPath = configPath
	}

	// Load keys
	keyFile := filepath.Join(configPath, defaultKeyFile)
	keyPair, err := crypto.LoadKeyPair(keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load keys: %w", err)
	}

	return &Client{
		config:        &config,
		keyPair:       keyPair,
		statusTracker: statusTracker,
	}, nil
}

func (c *Client) reportIP() error {
	// Get current public IP
	ip, err := c.getPublicIP()
	if err != nil {
		return fmt.Errorf("failed to get public IP: %w", err)
	}

	// Create report
	timestamp := time.Now()
	message := []byte(fmt.Sprintf("%s:%s:%d", c.config.DeviceID, ip, timestamp.Unix()))
	signature := crypto.Sign(message, c.keyPair.PrivateKey)

	report := models.IPReport{
		DeviceID:  c.config.DeviceID,
		IP:        ip,
		Timestamp: timestamp,
		Signature: signature,
	}

	// Send report
	data, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("failed to marshal report: %w", err)
	}

	url := c.config.ServerURL + "/api/report"
	resp, err := http.Post(url, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("failed to send report: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned error: %s - %s", resp.Status, string(body))
	}

	log.Printf("IP reported successfully: %s", ip)

	// Update status tracker
	c.statusTracker.mu.Lock()
	c.statusTracker.LastReport = timestamp
	c.statusTracker.LastReportIP = ip
	c.statusTracker.Error = ""
	c.statusTracker.mu.Unlock()

	return nil
}

func (c *Client) getPublicIP() (string, error) {
	// Try multiple services for reliability
	services := []string{
		"https://api.ipify.org",
		"https://icanhazip.com",
		"https://ifconfig.me/ip",
	}

	for _, service := range services {
		resp, err := http.Get(service)
		if err != nil {
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				continue
			}
			ip := string(bytes.TrimSpace(body))
			if ip != "" {
				return ip, nil
			}
		}
	}

	return "", fmt.Errorf("failed to get public IP from any service")
}

func generateDeviceID() string {
	return fmt.Sprintf("device-%d", time.Now().Unix())
}

func getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return hostname
}
