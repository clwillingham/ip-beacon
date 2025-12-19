# Changelog

## Version 2.2.0 - Static IP Ranges (2024-12-19)

### 📍 Static IP Range Support

#### Configuration
- **NEW:** Support for static IP ranges that bypass beacon authentication
- JSON configuration file format for defining IP ranges
- Two supported formats:
  - **CIDR Notation**: `192.168.1.0/24`, `10.0.0.0/8`, `127.0.0.0/8`
  - **IP Ranges**: `10.8.0.1-10.8.0.254`, `192.168.1.100-192.168.1.200`
- IPv4 and IPv6 support
- Server flag: `-ip-ranges=/path/to/config.json`

#### Behavior
- IP ranges are checked **before** beacon database lookups
- IPs matching a range bypass authentication entirely
- Perfect for local networks, VPNs, and localhost
- Configuration is file-based and read-only in UI
- Server restart required to update ranges

#### Web UI
- **NEW:** IP Ranges tab in management dashboard
- Displays all configured ranges with:
  - Range name and description
  - Range notation (CIDR or IP range format)
  - Type indicator (CIDR or range)
  - IP count per range
  - Configuration file path
- Auto-refresh every 30 seconds
- Read-only display (edit via config file)

#### API Changes
- Enhanced `/api/check` response:
  - Now includes `source` field: `"beacon"` or `"ip_range"`
  - Includes `range_name` when matched via IP range
- **NEW:** `/api/ip-ranges` endpoint:
  - GET: Returns all configured ranges with metadata
  - Includes config file path

#### Models
- `CheckIPResponse` updated with `source` and `range_name` fields
- **NEW:** `IPRange` model for range display

### 📚 Documentation
- README updated with Static IP Ranges section
- Example config file: `config/ip-ranges.example.json`
- Test config file: `config/ip-ranges.test.json`
- Full implementation plan: `IP_RANGES_IMPLEMENTATION_PLAN.md`

### 🔧 Implementation Details
- **NEW:** `server/ipranges.go` - IP range manager with CIDR/range parsing
- Thread-safe range matching with RWMutex
- Efficient CIDR matching using `net.IPNet.Contains()`
- IP range matching with inclusive bounds
- Startup logging of loaded ranges with IP counts

## Version 2.1.0 - Enhanced Security & Client Web UI (2024-12-19)

### 🔒 Major Security Enhancements

#### Token Hashing
- **BREAKING:** Registration tokens are now hashed with bcrypt (cost 12)
- Tokens cannot be retrieved after creation (shown only once)
- Token format changed to `tokenID:tokenValue` for validation
- Tokens are automatically deleted after successful registration (one-time use)
- Server returns 404 on invalid tokens (no information leakage)

#### Rate Limiting
- Failed registration attempts are rate limited (5 per 15 minutes per IP)
- Failed setup attempts rate limited on client (5 per 15 minutes)
- Prevents brute force attacks on registration tokens

### 🌐 Client Web UI

#### Setup Interface
- **NEW:** Web-based client setup at `http://localhost:8081`
- No more command-line initialization required
- Guided setup form with:
  - Server URL input with validation
  - Token input (shown as password field)
  - Device name (auto-populated with hostname)
  - Custom config directory selection
  - Report interval configuration
- Automatic keypair generation during setup
- Automatic registration after successful setup
- CSRF protection on setup form
- Beautiful, modern UI with gradients and animations

#### Status Dashboard
- **NEW:** Live status monitoring at `http://localhost:8081` (after setup)
- Real-time connection status indicator (connected/disconnected)
- Device information display
- Current public IP address
- Last report timestamp
- Registration status
- Auto-refresh every 30 seconds
- One-click reconfiguration option

### 📊 Database Changes
- **BREAKING:** `tokens` table: `token` column renamed to `token_hash`
- Removed `UNIQUE` constraint on token_hash (only validation happens, no lookups)
- Existing databases must be recreated for this version

### 🔧 API Changes

#### Modified Endpoints
- `POST /api/tokens` - Returns `TokenCreateResponse` with full token (only once)
- `GET /api/tokens` - Returns `Token` objects with hash hidden
- `POST /api/register` - Token is now **required** (no longer optional)
  - Returns 404 instead of 401 on invalid token (security)
  - Deletes token after successful registration
  - Rate limited by IP address

### 🚀 Client Changes

#### Removed
- `-init` flag removed (replaced by web UI)
- Manual config file editing no longer required
- Token field removed from config (only used during registration)

#### Added
- `-webui-port` flag to customize web UI port (default: 8081)
- Automatic web UI startup if not configured
- Status tracking for dashboard
- Config fields: `webui_port`, `config_path`

#### Behavior Changes
- Client automatically starts web UI on first run
- After configuration, web UI serves status dashboard
- Registration happens during setup (not on every start)
- Status tracker updates with each successful IP report

### 🛡️ Security Improvements
- ✅ Bcrypt token hashing (industry standard)
- ✅ One-time use tokens
- ✅ CSRF protection on client setup
- ✅ Rate limiting on both client and server
- ✅ No information leakage on authentication failures
- ✅ Tokens never stored in logs or retrievable after creation

### 📝 Migration Notes

#### Breaking Changes
1. **Database Schema**: Drop and recreate database (tokens table changed)
2. **Token Format**: Old tokens won't work, recreate all tokens
3. **Client Configuration**: All clients must be reconfigured via new web UI
4. **Registration Flow**: Token is now mandatory (no tokenless registration)

#### Migration Steps
1. Stop all clients and server
2. Delete old database file
3. Update server and client binaries
4. Start server
5. Create new tokens via server web UI
6. Start clients (will show setup UI)
7. Enter server URL and token to complete setup

### 🔗 Dependencies
- Added: `golang.org/x/crypto/bcrypt` for token hashing

---

## Version 2.0.0 - Phase 1: Token-Based Registration & Approval Workflow (2024-12-18)

### 🎉 Major New Features

#### Registration Tokens
- Create registration tokens from web UI
- Tokens can be enabled/disabled without deletion
- Optional expiration dates
- Auto-approve devices with valid tokens
- Manual approval for devices without tokens

#### Device Approval Workflow
- Devices now have statuses: `pending`, `approved`, `rejected`
- Pending registrations shown prominently in UI
- One-click approve/reject from web interface
- Only approved devices can report IPs

#### Enhanced Web UI
- Complete redesign with modern, tabbed interface
- Dashboard with statistics cards
- Three tabs: Active IPs, All Devices, Registration Tokens
- Pending registrations section (shown only when there are pending devices)
- Modal dialogs for token creation
- Copy-to-clipboard functionality
- Better visual feedback with colored badges

#### Client Self-Registration
- Clients automatically attempt to register on first run
- Support for registration tokens in config
- Clear status messages (approved/pending/error)
- Continues trying to report even if pending approval

### 📊 Database Changes
- Added `status`, `approved_at`, `approved_by` to devices table
- New `tokens` table for registration tokens
- Indexes for performance on status and active fields

### 🔧 API Changes

#### New Endpoints
- `GET /api/devices/pending` - List pending devices
- `POST /api/devices/approve/{id}` - Approve a device
- `POST /api/devices/reject/{id}` - Reject a device
- `GET /api/tokens` - List all tokens
- `POST /api/tokens` - Create new token
- `PATCH /api/tokens/{id}` - Update token (activate/deactivate)
- `DELETE /api/tokens/{id}` - Delete token

#### Modified Endpoints
- `POST /api/register` - Now supports optional `token` field
- `POST /api/report` - Now checks device approval status
- `GET /api/devices` - Returns devices with status info

### 🐛 Bug Fixes
- Fixed JavaScript error when no devices/IPs exist (null handling)
- Fixed database returning null instead of empty arrays

### 🔄 Breaking Changes
- Existing databases will need schema migration (automatic on server start)
- Old clients will work but won't auto-register (manual approval needed)
- Config format unchanged, but `token` field is now optional

### 📝 Migration Notes

**For Server:**
- Database schema updates automatically on start
- All existing devices will have status='pending' initially
- Admin should approve existing devices from web UI

**For Clients:**
- No changes required for existing clients
- To use new features, update config.json to add optional `token` field
- Clients can now self-register instead of manual curl commands

### 🚀 Upgrade Instructions

**Server:**
```bash
# Rebuild server
cd server
go build -o ../bin/ip-beacon-server .

# Restart server (database will auto-migrate)
./bin/ip-beacon-server -db=./data/ip-beacon.db
```

**Clients:**
```bash
# Rebuild client  
cd client
go build -o ../bin/ip-beacon-client .

# Existing clients work as-is
# For new clients, optionally add token to config.json
```

### 📖 Documentation Updates
- Updated README with token workflow
- Added token management examples
- Updated quick start guide
- Added API documentation for new endpoints

---

## Version 1.0.0 - Initial Release (2024-12-17)

Initial release with core features:
- Server with SQLite database
- Client IP reporting
- Ed25519 cryptographic authentication
- Web management UI
- Traefik/Nginx integration
- Docker support
