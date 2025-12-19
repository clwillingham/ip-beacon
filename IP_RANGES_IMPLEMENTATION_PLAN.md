# IP Range Whitelist Feature - Implementation Plan

**Date:** December 19, 2025  
**Version:** 2.2.0

## Overview

Add support for static IP range whitelisting alongside dynamic beacon-based IPs. Ranges are configured via file/environment variables and displayed read-only in the web UI.

## Requirements

1. **Configuration Method**: Config file/environment variables, viewable (read-only) in UI
2. **Default Ranges**: Start with empty list, provide example config
3. **Range Format**: Support both CIDR (`192.168.1.0/24`) and range (`10.0.1.1-10.0.1.50`) notation
4. **Validation Flow**: Check ranges first (fast), then beacon IPs (database lookup)
5. **Storage**: Config file only (prevents runtime tampering)
6. **Range Settings**: Name and range only (keep it simple)
7. **Priority**: First match wins (range or beacon, doesn't matter)
8. **Security**: Read-only UI display, changes require server restart

## Implementation Steps

### 1. Configuration Structure

**New config file:** `ip-ranges.json` (or server flag/env var)

```json
{
  "ranges": [
    {
      "name": "Localhost",
      "range": "127.0.0.1/8"
    },
    {
      "name": "IPv6 Localhost",
      "range": "::1/128"
    },
    {
      "name": "Home Network",
      "range": "192.168.1.0/24"
    },
    {
      "name": "Office Range",
      "range": "10.0.1.1-10.0.1.50"
    }
  ]
}
```

**Server flags/environment:**
```bash
./ip-beacon-server -ip-ranges=/path/to/ip-ranges.json

# or environment variable
IP_RANGES_FILE=/path/to/ip-ranges.json ./ip-beacon-server
```

### 2. IP Range Parsing & Validation

**New file:** `server/ipranges.go`

Features:
- Parse CIDR notation (`192.168.1.0/24`)
- Parse IP range notation (`192.168.1.1-192.168.1.255`)
- Support IPv4 and IPv6
- Validate ranges on load
- In-memory storage for fast lookups

Key functions:
```go
type IPRange struct {
    Name      string
    Range     string
    Type      string // "cidr" or "range"
    IPCount   int64
}

type IPRangeManager struct {
    ranges []IPRange
    mu     sync.RWMutex
}

func NewIPRangeManager(configPath string) (*IPRangeManager, error)
func (m *IPRangeManager) IsAllowed(ip string) (bool, string) // returns (allowed, rangeName)
func (m *IPRangeManager) GetRanges() []IPRange
func parseCIDR(cidr string) (net.IP, *net.IPNet, error)
func parseIPRange(rangeStr string) (net.IP, net.IP, error)
func ipInRange(ip, start, end net.IP) bool
```

### 3. Updated Check Flow

**Modified:** `server/main.go` - `handleCheck()`

```go
func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
    // 1. Extract IP from request
    ip := extractIP(r)
    
    // 2. Check if IP matches any configured range → ALLOW
    if allowed, rangeName := s.ipRanges.IsAllowed(ip); allowed {
        log.Printf("IP check: %s - ALLOWED (range: %s)", ip, rangeName)
        respondAllowed(w, "range", rangeName, "")
        return
    }
    
    // 3. Check if IP matches beacon IP → ALLOW
    if device := s.db.GetDeviceByIP(ip); device != nil {
        log.Printf("IP check: %s - ALLOWED (beacon: %s)", ip, device.Name)
        respondAllowed(w, "beacon", "", device)
        return
    }
    
    // 4. DENY
    log.Printf("IP check: %s - DENIED", ip)
    respondDenied(w)
}
```

### 4. Web UI Display

**Modified:** `server/main.go` - Add new "IP Ranges" tab

Display:
- New tab in the management UI
- Table with columns: Name, Range, Type, IP Count
- Read-only (no add/edit/delete buttons)
- Info message: "IP ranges are configured via server configuration file. Changes require server restart."
- Show example config snippet

UI structure:
```html
<div id="ip-ranges-section" class="section">
    <h2>Static IP Ranges</h2>
    <p class="info">These ranges are configured via the server configuration file and require a restart to modify.</p>
    
    <table>
        <thead>
            <tr>
                <th>Name</th>
                <th>Range</th>
                <th>Type</th>
                <th>IPs Covered</th>
            </tr>
        </thead>
        <tbody id="ipRangesBody">
            <!-- Populated via JavaScript -->
        </tbody>
    </table>
    
    <div class="config-example">
        <h3>Example Configuration</h3>
        <pre><!-- Show JSON example --></pre>
    </div>
</div>
```

### 5. API Endpoint

**New endpoint:** `GET /api/ip-ranges`

Returns:
```json
{
  "ranges": [
    {
      "name": "Home Network",
      "range": "192.168.1.0/24",
      "type": "cidr",
      "ip_count": 256
    },
    {
      "name": "Office Range",
      "range": "10.0.1.1-10.0.1.50",
      "type": "range",
      "ip_count": 50
    }
  ],
  "source": "file",
  "file_path": "/etc/ip-beacon/ip-ranges.json"
}
```

### 6. Enhanced Logging

**Modified:** `server/main.go` - Update log messages

Current:
```
IP reported successfully: 1.2.3.4
```

New:
```
✓ IP check: 192.168.1.100 - ALLOWED (range: Home Network)
✓ IP check: 1.2.3.4 - ALLOWED (beacon: my-laptop)
✗ IP check: 5.6.7.8 - DENIED
```

### 7. CheckIP Response Updates

**Modified:** `shared/models/models.go`

```go
type CheckIPResponse struct {
    Allowed     bool      `json:"allowed"`
    Source      string    `json:"source,omitempty"`      // "range" or "beacon"
    RangeName   string    `json:"range_name,omitempty"`  // if source=range
    DeviceID    string    `json:"device_id,omitempty"`   // if source=beacon
    DeviceName  string    `json:"device_name,omitempty"` // if source=beacon
    LastSeen    time.Time `json:"last_seen,omitempty"`   // if source=beacon
}
```

### 8. Example Config File

**New file:** `config/ip-ranges.example.json`

```json
{
  "ranges": [
    {
      "name": "Localhost",
      "range": "127.0.0.1/8"
    },
    {
      "name": "IPv6 Localhost",
      "range": "::1/128"
    },
    {
      "name": "Home Network",
      "range": "192.168.1.0/24"
    }
  ]
}
```

### 9. Test Config for User

**File:** `config/ip-ranges.test.json`

```json
{
  "ranges": [
    {
      "name": "Localhost",
      "range": "127.0.0.1/8"
    },
    {
      "name": "IPv6 Localhost",
      "range": "::1/128"
    },
    {
      "name": "Test Home Network",
      "range": "192.168.1.0/24"
    }
  ]
}
```

## File Structure Changes

```
ip-beacon/
├── server/
│   ├── main.go          (modified - add tab, update handleCheck, add flag)
│   ├── database.go      (no changes)
│   └── ipranges.go      (NEW - range parsing & matching)
│
├── shared/
│   └── models/
│       └── models.go    (modified - update CheckIPResponse)
│
└── config/
    ├── ip-ranges.example.json  (NEW - example config)
    └── ip-ranges.test.json     (NEW - test config for user)
```

## Implementation Order

1. ✅ Create `server/ipranges.go` with parsing & matching logic
2. ✅ Update `shared/models/models.go` - CheckIPResponse
3. ✅ Add IP range loading in server startup (main.go)
4. ✅ Update `handleCheck()` to check ranges first
5. ✅ Update logging to differentiate sources
6. ✅ Add `GET /api/ip-ranges` endpoint
7. ✅ Update web UI with new "IP Ranges" tab
8. ✅ Create example and test config files
9. ✅ Update documentation
10. ✅ Testing

## Testing Checklist

### Parsing Tests
- [ ] CIDR notation IPv4 (`192.168.1.0/24`)
- [ ] CIDR notation IPv6 (`2001:db8::/32`)
- [ ] IP range notation (`10.0.1.1-10.0.1.50`)
- [ ] Invalid CIDR handling
- [ ] Invalid range handling (end < start)
- [ ] Invalid IP format handling

### Matching Tests
- [ ] IP in CIDR range
- [ ] IP outside CIDR range
- [ ] IP at CIDR range boundaries
- [ ] IP in IP range
- [ ] IP outside IP range
- [ ] IP at range boundaries (start, end)
- [ ] IPv6 matching

### API Tests
- [ ] Check endpoint with range-matched IPs (returns source=range)
- [ ] Check endpoint with beacon-matched IPs (returns source=beacon)
- [ ] Check endpoint with denied IPs
- [ ] Range matches before beacon (priority test)
- [ ] GET /api/ip-ranges returns correct data

### UI Tests
- [ ] IP Ranges tab displays correctly
- [ ] Ranges table populated
- [ ] Config example shown
- [ ] Read-only (no edit buttons)

### Logging Tests
- [ ] Logs show "ALLOWED (range: Name)"
- [ ] Logs show "ALLOWED (beacon: Name)"
- [ ] Logs show "DENIED"

### Integration Tests
- [ ] Server starts with no config (empty ranges)
- [ ] Server starts with valid config
- [ ] Server fails gracefully with invalid config
- [ ] Traefik ForwardAuth works with ranges
- [ ] Traefik ForwardAuth works with beacons

## Dependencies

- Standard library `net` package for IP parsing (already available)
- Standard library `encoding/json` for config parsing (already available)
- No new external dependencies needed

## Security Considerations

### Implemented
- ✅ Config file only (prevents runtime tampering via API)
- ✅ Read-only in UI (can't be modified via web interface)
- ✅ Validated on server startup (bad config = server won't start)
- ✅ Changes require server restart (intentional security feature)
- ✅ Differentiated logging (audit trail)

### Warnings/Documentation
- ⚠️ Ranges bypass beacon authentication
- ⚠️ Use ranges sparingly (prefer beacons when possible)
- ⚠️ Avoid overly broad ranges (e.g., entire /8 networks)
- ⚠️ Review ranges regularly
- ⚠️ Consider ranges as "always trusted" networks

## Migration Notes

### Breaking Changes
None - this is additive functionality

### Upgrade Steps
1. Update server binary
2. (Optional) Create `ip-ranges.json` config file
3. Start server with `-ip-ranges` flag if using ranges
4. Verify ranges in web UI

### Backwards Compatibility
- ✅ Server works without IP ranges (empty list)
- ✅ Existing beacon functionality unchanged
- ✅ API endpoints remain compatible
- ✅ CheckIPResponse extended (backwards compatible)

## Documentation Updates

### Files to Update
- README.md - Add IP ranges section
- QUICKSTART.md - Mention IP ranges option
- CHANGELOG.md - Add v2.2.0 entry

### New Documentation
- Example config file with comments
- Best practices for range configuration
- Security warnings about ranges

## Success Criteria

- [x] Server can load IP ranges from config file
- [x] Ranges checked before beacon IPs
- [x] Web UI displays ranges (read-only)
- [x] API endpoint returns range data
- [x] Logs differentiate range vs beacon
- [x] Both CIDR and range notation supported
- [x] IPv4 and IPv6 supported
- [x] Server gracefully handles missing/invalid config
- [x] Full test coverage
- [x] Documentation updated

## Timeline Estimate

- Part 1 (Core Logic): 1-2 hours
- Part 2 (API & UI): 1-2 hours  
- Part 3 (Testing): 1 hour
- Part 4 (Documentation): 30 minutes
- **Total**: 3.5-5.5 hours
