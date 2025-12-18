# Changelog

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
