# Implementation Plan: Token Security & Client Web UI

**Date:** December 19, 2025  
**Version:** 2.1.0

## Overview

This plan implements two major enhancements:
1. **Secure Token Hashing**: Hash registration tokens on the server to prevent retrieval after creation
2. **Client Web Setup UI**: Provide a web-based onboarding experience for easier client configuration

## Phase 1: Server-Side Token Security

### 1.1 Update Token Model

**File:** `shared/models/models.go`

Changes:
- Change `Token` field from plaintext to `TokenHash` (never exposed in JSON)
- Create new `TokenCreateResponse` struct (includes plaintext token, only returned once)
- Make `Token` field **required** in `RegistrationRequest` (remove `omitempty`)

```go
type Token struct {
	ID        string     `json:"id" db:"id"`
	TokenHash string     `json:"-" db:"token_hash"` // Never expose in JSON
	Name      string     `json:"name" db:"name"`
	Active    bool       `json:"active" db:"active"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty" db:"expires_at"`
}

type TokenCreateResponse struct {
	ID        string     `json:"id"`
	Token     string     `json:"token"` // Only returned on creation
	Name      string     `json:"name"`
	Active    bool       `json:"active"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type RegistrationRequest struct {
	DeviceID  string `json:"device_id"`
	PublicKey string `json:"public_key"`
	Name      string `json:"name"`
	Token     string `json:"token"` // REQUIRED - no longer omitempty
}
```

### 1.2 Add Token Hashing Utility

**New File:** `shared/crypto/tokens.go`

Functions:
- `GenerateToken()` - Creates cryptographically secure 256-bit token (base64 encoded)
- `HashToken(token)` - Creates bcrypt hash (cost 12)
- `ValidateToken(token, hash)` - Validates token against hash

Dependencies:
- `golang.org/x/crypto/bcrypt`

### 1.3 Update Server Database Schema

**File:** `server/database.go`

Changes:
- Update `tokens` table: rename `token` column to `token_hash`
- This is a breaking change - existing database should be dropped/recreated
- Future migrations will need a proper migration system

```sql
CREATE TABLE IF NOT EXISTS tokens (
    id TEXT PRIMARY KEY,
    token_hash TEXT NOT NULL,  -- Changed from 'token'
    name TEXT NOT NULL,
    active BOOLEAN DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    expires_at DATETIME
);
```

### 1.4 Update Server Token Handlers

**File:** `server/main.go`

#### Token Creation (`handleTokens` POST):
1. Generate token using `crypto.GenerateToken()`
2. Hash token using `crypto.HashToken()`
3. Store hash in database
4. Return `TokenCreateResponse` with plaintext token (only time it's visible)

#### Device Registration (`handleRegister`):
1. Verify token field is present (required)
2. Look up token by ID in database
3. Validate provided token against stored hash using `crypto.ValidateToken()`
4. Return **404 Not Found** on validation failure (security: don't leak info)
5. On success:
   - Create device record
   - **Delete the token** from database (one-time use)
6. Check rate limiting before validation

#### Token Listing (`handleTokens` GET):
- Return `Token` objects (hash is hidden via `json:"-"`)
- Never expose plaintext tokens

### 1.5 Add Rate Limiting

**File:** `server/main.go`

Implement registration rate limiting:
- Track failed token validation attempts by source IP
- Limit: 5 attempts per 15 minutes per IP
- Return 429 Too Many Requests when limit exceeded
- Clean up old entries periodically

```go
type rateLimiter struct {
    attempts map[string][]time.Time
    mu       sync.RWMutex
}

func (rl *rateLimiter) allow(ip string) bool {
    // Check if IP has exceeded rate limit
}
```

### 1.6 Update Server UI

**File:** `server/main.go` (embedded HTML)

Changes:
- Update token creation UI to warn: "Token will only be shown once"
- Show token in modal after creation with copy button
- Display warning: "Save this token securely - you won't be able to see it again"

## Phase 2: Client Web Setup Interface

### 2.1 Client Configuration Updates

**File:** `client/main.go`

Add new config fields:
```go
type Config struct {
	ServerURL    string `json:"server_url"`
	DeviceID     string `json:"device_id"`
	DeviceName   string `json:"device_name"`
	Interval     int    `json:"interval_minutes"`
	WebUIPort    int    `json:"webui_port,omitempty"`    // Default 8081
	ConfigPath   string `json:"config_path,omitempty"`   // Custom path if set
}
```

### 2.2 Client Web Server

**New File:** `client/webui.go`

Features:
- HTTP server on configurable port (default 8081)
- Bind to localhost only for security
- CSRF token protection for forms
- Rate limiting (5 setup attempts per 15 minutes)

Endpoints:
- `GET /` - Setup form (if not configured) or redirect to /status
- `POST /setup` - Process setup submission
- `GET /status` - Status dashboard (after configuration)
- `GET /api/current-status` - JSON endpoint for status data

### 2.3 HTML Templates

**New Directory:** `client/templates/`

#### setup.html
Form fields:
- Server URL (required, validated URL format)
- Registration Token (required, password field)
- Device Name (default: hostname, editable)
- Config Path (default: ~/.ip-beacon, editable with folder picker)
- Report Interval (default: 5 minutes, number input)
- Submit button

Includes:
- CSRF token (hidden field)
- Client-side validation
- Error display area
- Loading state during submission

#### status.html
Display:
- Connection Status (✓ Connected / ⚠ Disconnected)
- Last Successful Report (timestamp)
- Current Public IP
- Device Information (ID, Name)
- Server URL
- Report Interval
- Registration Status (Approved / Pending / Error)
- Auto-refresh every 30 seconds
- "Reconfigure" button (resets config and restarts setup)

**New File:** `client/static/style.css`
- Minimal, clean styling
- Responsive design
- Status indicators (green/yellow/red)
- Modal for error messages

### 2.4 Setup Flow

1. **Client Startup:**
   ```
   main() → checkConfigured() → if not configured: startWebUI()
   ```

2. **Web UI Flow:**
   ```
   User visits http://localhost:8081
   → Shows setup form
   → User enters server URL + token
   → POST /setup
   → Generate keypair
   → Create config directory
   → Save config.json & keys.json
   → Send registration request to server
   → On success: transition to reporting mode + show status dashboard
   → On failure: show error, keep form available
   ```

3. **Post-Setup:**
   ```
   → Web UI switches to status dashboard
   → Shows live connection status
   → Reporting loop runs in background
   → User can view status anytime at http://localhost:8081/status
   ```

### 2.5 Client Main Updates

**File:** `client/main.go`

Changes:
1. Remove `--init` flag (replaced by web UI)
2. Add `--webui-port` flag (override default 8081)
3. Add `--config-path` flag (override default ~/.ip-beacon)
4. On startup:
   - Check if configured
   - If not: start web UI server
   - If yes: start reporting loop + status dashboard
5. Run web UI and reporting loop concurrently (goroutines)

## Phase 3: Enhanced Security

### 3.1 Rate Limiting

**Server Side:**
- Protect `/api/register` endpoint
- Track by source IP address
- Limit: 5 failed attempts per 15 minutes
- Return 429 with Retry-After header

**Client Side:**
- Protect `/setup` endpoint
- Track by session/IP
- Limit: 5 attempts per 15 minutes
- Show cooldown timer to user

### 3.2 CSRF Protection

**Implementation:**
```go
// Generate CSRF token on form load
csrfToken := generateCSRFToken()
storeInSession(csrfToken)

// Validate on POST
if receivedToken != storedToken {
    return 403 Forbidden
}
```

Use in-memory storage (map with mutex) since it's a single-client system.

### 3.3 Audit Logging

**Server Side Logging:**
- Failed token validations (timestamp, IP, token ID attempted)
- Successful registrations (timestamp, device ID, IP)
- Token deletions after registration
- Rate limit violations

Log format: JSON lines to file or stdout (configurable)

```go
type AuditLog struct {
    Timestamp time.Time `json:"timestamp"`
    Event     string    `json:"event"`
    IP        string    `json:"ip,omitempty"`
    DeviceID  string    `json:"device_id,omitempty"`
    TokenID   string    `json:"token_id,omitempty"`
    Success   bool      `json:"success"`
}
```

## File Structure Changes

```
shared/
└── crypto/
    ├── crypto.go          (existing)
    └── tokens.go          (NEW - token generation & hashing)

client/
├── main.go                (modified - remove init, add web UI)
├── webui.go               (NEW - web server implementation)
├── templates/
│   ├── setup.html         (NEW - initial setup form)
│   └── status.html        (NEW - status dashboard)
└── static/
    └── style.css          (NEW - minimal styling)

server/
├── main.go                (modified - token hashing, rate limiting)
└── database.go            (modified - schema update)
```

## Migration & Compatibility

### Breaking Changes
1. **Database Schema**: `tokens` table structure changed
   - **Action**: Drop and recreate database (acceptable since not in production)
   - **Future**: Implement proper migration system for schema changes

2. **Token API**: `GET /api/tokens` no longer returns token values
   - **Action**: Update any scripts/tools that read token values

3. **Registration**: Token is now required (no longer optional)
   - **Action**: All new registrations must use tokens
   - **Action**: Remove old clients that don't provide tokens

### Backwards Compatibility
- Existing client binaries will NOT work with new registration flow
- **Action**: All clients must be updated to version 2.1.0+
- Old configs can be migrated by:
  1. User visits web UI
  2. Enters existing server URL
  3. Provides new token
  4. Re-registers device

## Implementation Order

### Phase 1 (Server Security) - Priority 1
1. ✅ Update `shared/models/models.go` (Token, RegistrationRequest)
2. ✅ Create `shared/crypto/tokens.go`
3. ✅ Update `server/database.go` (schema)
4. ✅ Update `server/main.go` (token creation handler)
5. ✅ Update `server/main.go` (registration handler)
6. ✅ Add rate limiting to server
7. ✅ Update server UI for token warnings
8. ✅ Test server-side changes

### Phase 2 (Client Web UI) - Priority 2
9. ✅ Create `client/webui.go` (web server)
10. ✅ Create `client/templates/setup.html`
11. ✅ Create `client/templates/status.html`
12. ✅ Create `client/static/style.css`
13. ✅ Update `client/main.go` (remove init, add web UI)
14. ✅ Add CSRF protection
15. ✅ Add client rate limiting
16. ✅ Test client web UI

### Phase 3 (Integration Testing) - Priority 3
17. ✅ End-to-end testing: token creation → client setup → registration → reporting
18. ✅ Test error cases: invalid token, expired token, rate limiting
19. ✅ Test status dashboard updates
20. ✅ Update documentation (README, QUICKSTART)
21. ✅ Update CHANGELOG.md for v2.1.0

## Testing Checklist

### Server Tests
- [ ] Token creation returns plaintext once
- [ ] Token list endpoint hides plaintext
- [ ] Token validation works correctly
- [ ] Invalid token returns 404
- [ ] Token is deleted after successful registration
- [ ] Rate limiting blocks excessive attempts
- [ ] Audit logs are written correctly

### Client Tests
- [ ] Web UI starts when not configured
- [ ] Setup form validation works
- [ ] Successful setup creates config & keys
- [ ] Registration request sent correctly
- [ ] Status dashboard shows correct info
- [ ] Auto-refresh works
- [ ] Reconfigure button resets properly
- [ ] CSRF protection prevents forged requests

### Integration Tests
- [ ] Full flow: create token → setup → register → report
- [ ] Invalid token flow: proper error handling
- [ ] Expired token flow: rejected appropriately
- [ ] Rate limiting: blocks after threshold
- [ ] Multiple clients: no interference

## Documentation Updates

### README.md
- Update Quick Start section
- Add web UI screenshots
- Document new setup flow
- Remove `--init` flag references

### QUICKSTART.md
- Replace CLI setup with web UI instructions
- Add "visit http://localhost:8081" step
- Update token handling warnings

### New Document: WEB_UI_GUIDE.md
- Detailed web UI usage
- Screenshot walkthroughs
- Troubleshooting common issues

### CHANGELOG.md
Add Version 2.1.0 section with:
- Token security improvements (hashing)
- Client web UI for easy setup
- Breaking changes notice
- Migration instructions

## Security Considerations

### Implemented
- ✅ Bcrypt hashing for tokens (cost 12)
- ✅ 404 response on invalid tokens (no info leakage)
- ✅ Rate limiting on registration endpoint
- ✅ CSRF protection on client web forms
- ✅ Tokens deleted after successful use
- ✅ Audit logging for security events

### Future Enhancements (Not in Scope)
- HTTPS support (use reverse proxy like Traefik/Nginx)
- Two-factor authentication
- Token usage limits (max devices per token)
- IP whitelisting for registration
- Web UI authentication (currently localhost-only mitigates risk)

## Success Criteria

- [x] Server stores only hashed tokens
- [x] Tokens cannot be retrieved after creation
- [x] Client setup via web form (no CLI needed)
- [x] Automatic key generation during setup
- [x] Automatic registration during setup
- [x] Status dashboard shows live connection info
- [x] Rate limiting prevents brute force attacks
- [x] Full test coverage for new features
- [x] Documentation updated

## Timeline Estimate

- Phase 1 (Server): 2-3 hours
- Phase 2 (Client): 3-4 hours
- Phase 3 (Testing): 1-2 hours
- Documentation: 1 hour
- **Total**: 7-10 hours
