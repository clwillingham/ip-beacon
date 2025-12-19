package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sync"
)

// IPRange represents a static IP range configuration
type IPRange struct {
	Name    string `json:"name"`
	Range   string `json:"range"`
	Type    string `json:"type"`     // "cidr" or "range"
	IPCount int64  `json:"ip_count"` // number of IPs covered
}

// IPRangeConfig represents the structure of the IP ranges config file
type IPRangeConfig struct {
	Ranges []struct {
		Name  string `json:"name"`
		Range string `json:"range"`
	} `json:"ranges"`
}

// IPRangeManager manages static IP ranges
type IPRangeManager struct {
	ranges   []IPRange
	cidrs    []cidrEntry
	ipRanges []ipRangeEntry
	mu       sync.RWMutex
	filePath string
}

type cidrEntry struct {
	name    string
	network *net.IPNet
	ipCount int64
}

type ipRangeEntry struct {
	name    string
	start   net.IP
	end     net.IP
	ipCount int64
}

// NewIPRangeManager creates a new IP range manager from a config file
func NewIPRangeManager(configPath string) (*IPRangeManager, error) {
	manager := &IPRangeManager{
		ranges:   []IPRange{},
		cidrs:    []cidrEntry{},
		ipRanges: []ipRangeEntry{},
		filePath: configPath,
	}

	// If no config path provided, return empty manager
	if configPath == "" {
		return manager, nil
	}

	// Check if file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return manager, nil // Empty manager if file doesn't exist
	}

	// Load and parse config
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read IP ranges config: %w", err)
	}

	var config IPRangeConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse IP ranges config: %w", err)
	}

	// Parse each range
	for _, r := range config.Ranges {
		if err := manager.addRange(r.Name, r.Range); err != nil {
			return nil, fmt.Errorf("invalid range %q (%s): %w", r.Name, r.Range, err)
		}
	}

	return manager, nil
}

// addRange adds a range to the manager (parses and validates)
func (m *IPRangeManager) addRange(name, rangeStr string) error {
	// Try parsing as CIDR first
	if _, ipNet, err := net.ParseCIDR(rangeStr); err == nil {
		ipCount := calculateCIDRSize(ipNet)
		m.cidrs = append(m.cidrs, cidrEntry{
			name:    name,
			network: ipNet,
			ipCount: ipCount,
		})
		m.ranges = append(m.ranges, IPRange{
			Name:    name,
			Range:   rangeStr,
			Type:    "cidr",
			IPCount: ipCount,
		})
		return nil
	}

	// Try parsing as IP range (start-end)
	start, end, err := parseIPRange(rangeStr)
	if err != nil {
		return fmt.Errorf("invalid range format (not CIDR or IP range): %w", err)
	}

	ipCount := calculateRangeSize(start, end)
	m.ipRanges = append(m.ipRanges, ipRangeEntry{
		name:    name,
		start:   start,
		end:     end,
		ipCount: ipCount,
	})
	m.ranges = append(m.ranges, IPRange{
		Name:    name,
		Range:   rangeStr,
		Type:    "range",
		IPCount: ipCount,
	})

	return nil
}

// IsAllowed checks if an IP is allowed by any configured range
// Returns (allowed, rangeName)
func (m *IPRangeManager) IsAllowed(ipStr string) (bool, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false, ""
	}

	// Check CIDR ranges
	for _, cidr := range m.cidrs {
		if cidr.network.Contains(ip) {
			return true, cidr.name
		}
	}

	// Check IP ranges
	for _, r := range m.ipRanges {
		if ipInRange(ip, r.start, r.end) {
			return true, r.name
		}
	}

	return false, ""
}

// GetRanges returns all configured ranges
func (m *IPRangeManager) GetRanges() []IPRange {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Return a copy
	result := make([]IPRange, len(m.ranges))
	copy(result, m.ranges)
	return result
}

// GetFilePath returns the config file path
func (m *IPRangeManager) GetFilePath() string {
	return m.filePath
}

// parseIPRange parses an IP range in format "start-end"
func parseIPRange(rangeStr string) (net.IP, net.IP, error) {
	// Try to find the dash separator
	var startStr, endStr string
	dashFound := false

	for i, c := range rangeStr {
		if c == '-' {
			startStr = rangeStr[:i]
			endStr = rangeStr[i+1:]
			dashFound = true
			break
		}
	}

	if !dashFound {
		return nil, nil, fmt.Errorf("range must be in format 'start-end'")
	}

	start := net.ParseIP(startStr)
	end := net.ParseIP(endStr)

	if start == nil {
		return nil, nil, fmt.Errorf("invalid start IP: %s", startStr)
	}
	if end == nil {
		return nil, nil, fmt.Errorf("invalid end IP: %s", endStr)
	}

	// Normalize to same IP version
	if start.To4() != nil && end.To4() != nil {
		start = start.To4()
		end = end.To4()
	} else if start.To16() != nil && end.To16() != nil {
		start = start.To16()
		end = end.To16()
	} else {
		return nil, nil, fmt.Errorf("start and end IPs must be same version (IPv4 or IPv6)")
	}

	// Verify start <= end
	if compareIP(start, end) > 0 {
		return nil, nil, fmt.Errorf("start IP must be less than or equal to end IP")
	}

	return start, end, nil
}

// ipInRange checks if an IP is within a range [start, end]
func ipInRange(ip, start, end net.IP) bool {
	// Normalize all to same format
	if ip.To4() != nil {
		ip = ip.To4()
		start = start.To4()
		end = end.To4()
	} else {
		ip = ip.To16()
		start = start.To16()
		end = end.To16()
	}

	return compareIP(ip, start) >= 0 && compareIP(ip, end) <= 0
}

// compareIP compares two IPs (-1: a<b, 0: a==b, 1: a>b)
func compareIP(a, b net.IP) int {
	// Ensure same length
	if len(a) != len(b) {
		return 0 // shouldn't happen if normalized
	}

	for i := 0; i < len(a); i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

// calculateCIDRSize calculates the number of IPs in a CIDR range
func calculateCIDRSize(ipNet *net.IPNet) int64 {
	ones, bits := ipNet.Mask.Size()
	if bits == 32 { // IPv4
		return 1 << uint(bits-ones)
	}
	// IPv6 - cap at max int64 for display purposes
	if bits-ones > 63 {
		return 9223372036854775807 // max int64
	}
	return 1 << uint(bits-ones)
}

// calculateRangeSize calculates the number of IPs between start and end
func calculateRangeSize(start, end net.IP) int64 {
	// Convert IPs to big integers and subtract
	startInt := ipToInt(start)
	endInt := ipToInt(end)

	// Add 1 because range is inclusive
	diff := endInt - startInt + 1
	if diff < 0 {
		return 0
	}
	return diff
}

// ipToInt converts an IP to an integer (for IPv4)
func ipToInt(ip net.IP) int64 {
	if ip.To4() != nil {
		ip = ip.To4()
		return int64(ip[0])<<24 | int64(ip[1])<<16 | int64(ip[2])<<8 | int64(ip[3])
	}
	// For IPv6, just return a simplified count (first 64 bits)
	var result int64
	for i := 0; i < 8 && i < len(ip); i++ {
		result = (result << 8) | int64(ip[i])
	}
	return result
}
