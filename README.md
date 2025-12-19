# IP Beacon - Dynamic IP Whitelist System

A self-hosted, distributed IP whitelist system with client beacons that report their IP addresses to a central server. Perfect for controlling access to your home server without depending on third-party services like Cloudflare.

## 🎯 Features

- **Ed25519 Cryptographic Authentication** - Clients sign their IP reports, server verifies signatures
- **Token-Based Registration** - Secure one-time registration tokens with bcrypt hashing
- **Web-Based Client Setup** - Beautiful web UI for easy client configuration
- **Live Status Dashboard** - Monitor client connection status in real-time
- **Dynamic IP Support** - Clients report IP changes automatically (configurable interval)
- **Automatic Expiration** - IPs expire if clients don't check in (default: 15 minutes)
- **Web Management UI** - View active IPs, manage devices, and create registration tokens
- **Traefik Integration** - ForwardAuth middleware for seamless reverse proxy integration
- **Rate Limiting** - Protection against brute force attacks
- **Lightweight** - Go-based client runs on anything (Pi, Docker, Windows, Mac, Linux)
- **No External Dependencies** - Just SQLite for storage

## 🏗️ Architecture

```
┌─────────────────┐
│  Client Devices │  (Report IP every 5 min)
│  with Beacons   │
└────────┬────────┘
         │ Ed25519 Signed Reports
         ↓
┌─────────────────────────────────┐
│  IP Beacon Server               │
│  - Verify signatures            │
│  - Store IPs in SQLite          │
│  - Management API & UI          │
└────────┬────────────────────────┘
         │
         ↓ ForwardAuth
┌─────────────────────────────────┐
│  Traefik (Reverse Proxy)        │
│  - Checks IP against whitelist  │
└────────┬────────────────────────┘
         │
         ↓
┌─────────────────┐
│  Your Services  │
└─────────────────┘
```

## 📋 Prerequisites

- Go 1.21+ (for building from source)
- Docker & Docker Compose (for containerized deployment)
- SQLite3 (included in Docker images)

## 🚀 Quick Start

### 1. Start the Server

#### Option A: Docker Compose (Recommended)

```bash
# Clone the repository
git clone https://github.com/clwillingham/ip-beacon.git
cd ip-beacon

# Start the server
docker-compose up -d ip-beacon-server

# Server is now running on http://localhost:8080
```

#### Option B: Build from Source

```bash
# Install dependencies
go mod download

# Build server
make server

# Run server
./bin/ip-beacon-server -db=./data/ip-beacon.db -port=8080
```

### 2. Create a Registration Token

1. Open your browser to `http://localhost:8080`
2. Navigate to the **Tokens** tab
3. Click **Create Token**
4. Enter a name (e.g., "my-laptop")
5. Click **Create**
6. **IMPORTANT:** Copy the token immediately - it won't be shown again!

Token format: `token-xxxxx:yyy...` (you'll need the entire string)

### 3. Setup Client

#### Install Client

**Option A: Download Pre-built Binary**
```bash
# Download the binary for your platform from releases
wget https://github.com/clwillingham/ip-beacon/releases/latest/download/ip-beacon-client-linux-amd64
chmod +x ip-beacon-client-linux-amd64
sudo mv ip-beacon-client-linux-amd64 /usr/local/bin/ip-beacon-client
```

**Option B: Build from Source**
```bash
make client
sudo make install-client
```

#### Configure Client (Web UI)

```bash
# Start the client
ip-beacon-client

# Output:
# Client not configured. Starting web setup interface...
# Visit http://localhost:8081 to configure
# Waiting for setup to complete...
```

Then open your browser to `http://localhost:8081` and:

1. **Server URL**: Enter your server's URL (e.g., `http://your-server:8080`)
2. **Registration Token**: Paste the token you created earlier
3. **Device Name**: Enter a friendly name (pre-filled with hostname)
4. **Config Directory**: Leave default or customize
5. **Report Interval**: How often to report IP (default: 5 minutes)
6. Click **Setup Client**

The client will:
- ✅ Generate cryptographic keys automatically
- ✅ Register with the server using the token
- ✅ Start reporting IP address immediately
- ✅ Show live status dashboard

**That's it!** No manual key exchange, no config file editing, no restarts needed.

### 4. Run Client as a Service (Optional)

**Systemd (Linux):**
```bash
sudo cp systemd/ip-beacon-client.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable ip-beacon-client
sudo systemctl start ip-beacon-client
```

**Docker:**
```bash
docker run -d \
  --name ip-beacon-client \
  -v ~/.ip-beacon:/config \
  -p 8081:8081 \
  --restart unless-stopped \
  ip-beacon-client:latest
```

### 5. Monitor Status

Visit the client web UI anytime at `http://localhost:8081` to see:
- ✅ Connection status (connected/disconnected)
- 📍 Current public IP
- 🕐 Last successful report time
- 📊 Device information
- ⚙️ Configuration details

## 🔧 Traefik Integration

Add the ForwardAuth middleware to your Traefik configuration:

### Docker Labels

```yaml
services:
  your-service:
    image: your-app
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.app.rule=Host(`yourdomain.com`)"
      - "traefik.http.routers.app.entrypoints=websecure"
      - "traefik.http.routers.app.tls.certresolver=letsencrypt"
      # Add IP whitelist middleware
      - "traefik.http.routers.app.middlewares=ip-whitelist"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.trustForwardHeader=true"
```

### Traefik File Configuration

```yaml
http:
  middlewares:
    ip-whitelist:
      forwardAuth:
        address: "http://ip-beacon-server:8080/api/check"
        trustForwardHeader: true

  routers:
    my-router:
      rule: "Host(`yourdomain.com`)"
      middlewares:
        - ip-whitelist
      service: my-service
```

## � Static IP Ranges

You can configure static IP ranges that are always whitelisted, bypassing beacon authentication. Perfect for local networks, VPNs, and localhost.

### Configuration

Create a JSON file with your IP ranges:

```json
{
  "ranges": [
    {
      "name": "Localhost",
      "range": "127.0.0.0/8"
    },
    {
      "name": "Local Network",
      "range": "192.168.1.0/24"
    },
    {
      "name": "VPN Range",
      "range": "10.8.0.1-10.8.0.254"
    }
  ]
}
```

### Supported Formats

- **CIDR Notation**: `192.168.1.0/24`, `10.0.0.0/8`, `127.0.0.0/8`
- **IP Ranges**: `10.8.0.1-10.8.0.254`, `192.168.1.100-192.168.1.200`
- **IPv6 Support**: `::1/128`, `fe80::/10`

### Usage

Start the server with the `-ip-ranges` flag:

```bash
./ip-beacon-server -db=ip-beacon.db -port=8080 -ip-ranges=config/ip-ranges.json
```

Or with Docker:

```yaml
services:
  ip-beacon-server:
    image: ip-beacon-server:latest
    volumes:
      - ./config/ip-ranges.json:/config/ip-ranges.json
    command: ["-ip-ranges=/config/ip-ranges.json"]
```

### Behavior

- ✅ **Priority**: IP ranges are checked **before** beacons
- ✅ **Bypass**: IPs matching a range bypass beacon authentication entirely
- ✅ **Read-Only**: Ranges are configured via file, displayed read-only in UI
- ✅ **Hot Reload**: Requires server restart to update ranges

### Example Configuration

See `config/ip-ranges.example.json` for a complete example.

### API Response

When an IP matches a range, the `/api/check` response includes:

```json
{
  "allowed": true,
  "source": "ip_range",
  "range_name": "Local Network"
}
```

## �🖥️ Management UI

### Server Dashboard (`http://your-server:8080`)

Features:
- **Active IPs Tab**: View all currently active IPs with device names and timestamps
- **Devices Tab**: Manage all registered devices
  - Approve/reject pending registrations
  - Delete devices
  - View device status
- **Tokens Tab**: Manage registration tokens
  - Create new tokens (shown only once!)
  - Enable/disable tokens
  - Delete tokens
  - View token creation dates- **IP Ranges Tab**: View configured static IP ranges
  - Display all loaded ranges
  - View range type (CIDR or IP range)
  - See IP count per range
  - Read-only (managed via config file)
### Client Dashboard (`http://localhost:8081`)

**Setup Interface** (first run):
- Guided setup form with validation
- Automatic key generation
- Immediate registration
- Beautiful gradient UI

**Status Dashboard** (after setup):
- Live connection status indicator
- Current public IP address
- Last report timestamp  
- Device information
- Auto-refresh every 30 seconds
- One-click reconfigure option

## 📡 API Endpoints

### Server Endpoints

#### Create Token
```bash
POST /api/tokens
{
  "name": "My Device Token",
  "expires_at": "2024-12-31T23:59:59Z"  # Optional
}

Response:
{
  "id": "token-123",
  "token": "token-123:abc...xyz",  # Full token - only shown once!
  "name": "My Device Token",
  "active": true,
  "created_at": "2024-01-01T12:00:00Z"
}
```

#### Register Device
```bash
POST /api/register
{
  "device_id": "device-123",
  "public_key": "base64-encoded-key",
  "name": "Device Name",
  "token": "token-123:abc...xyz"  # Required
}

# Returns 404 if token is invalid (security feature)
# Token is automatically deleted after successful registration
```

#### Report IP (Client)
```bash
POST /api/report
{
  "device_id": "device-123",
  "ip": "1.2.3.4",
  "timestamp": "2024-01-01T12:00:00Z",
  "signature": "base64-signature"
}
```

#### Check IP (Traefik)
```bash
GET /api/check?ip=1.2.3.4
# or
GET /api/check
# (uses X-Forwarded-For header)

Response (when IP matches a beacon):
{
  "allowed": true,
  "source": "beacon",
  "device_id": "device-123",
  "device_name": "my-laptop",
  "last_seen": "2024-01-01T12:00:00Z"
}

Response (when IP matches a static range):
{
  "allowed": true,
  "source": "ip_range",
  "range_name": "Local Network"
}
```

#### List Devices
```bash
GET /api/devices
```

#### Delete Device
```bash
DELETE /api/devices/{device_id}
```

#### List Active IPs
```bash
GET /api/ips
```

#### List IP Ranges
```bash
GET /api/ip-ranges

Response:
{
  "ranges": [
    {
      "name": "Local Network",
      "range": "192.168.1.0/24",
      "type": "cidr",
      "ip_count": 256
    }
  ],
  "configPath": "/path/to/config.json"
}
```

## ⚙️ Configuration

### Server Configuration

```bash
./ip-beacon-server \
  -db=/path/to/database.db \
  -port=8080 \
  -expiration=15 \  # Minutes until IP expires
  -ip-ranges=/path/to/ip-ranges.json  # Optional static IP ranges
```

### Client Configuration

The client can be configured via:

**Web UI** (recommended for first-time setup):
- Visit `http://localhost:8081` when client starts
- Fill in the setup form

**Config File** (for advanced users or automation):

Located at `~/.ip-beacon/config.json`:

```json
{
  "server_url": "https://your-server.com",
  "device_id": "unique-device-id",
  "device_name": "friendly-name",
  "interval_minutes": 5,
  "webui_port": 8081,
  "config_path": "/home/user/.ip-beacon"
}
```

**Command Line Flags**:
```bash
ip-beacon-client \
  -config=/custom/path \
  -webui-port=8082
```

## 🔒 Security Considerations

### Built-in Security Features

1. **Token Hashing** - Registration tokens are hashed with bcrypt (cost 12)
2. **One-Time Tokens** - Tokens are automatically deleted after successful registration
3. **Rate Limiting** - 5 failed registration attempts per 15 minutes per IP
4. **No Information Leakage** - Invalid tokens return 404 (not 401/403)
5. **CSRF Protection** - Client web UI protected against CSRF attacks
6. **Ed25519 Signatures** - All IP reports are cryptographically signed

### Best Practices

1. **HTTPS** - Always use HTTPS for the server in production
2. **Defense in Depth** - Use alongside authentication (SSO, 2FA, OAuth)
3. **Key Protection** - Client private keys stored in `~/.ip-beacon/` (0600 permissions)
4. **Token Security** - Treat tokens like passwords, store securely
5. **Regular Updates** - Keep both client and server updated
6. **Not Foolproof** - VPNs and proxies can bypass IP-based restrictions

## 📦 Building

```bash
# Build everything
make all

# Build for specific platforms
make build-all

# Build Docker images
make docker-all

# Clean build artifacts
make clean
```

## 🛠️ Development

```bash
# Run server locally
make server
./bin/ip-beacon-server -db=./data/ip-beacon.db

# Run client locally
make client
./bin/ip-beacon-client

# Run tests
make test

# Clean build artifacts
make clean
```

## 📊 Monitoring

### View Logs

**Docker:**
```bash
docker-compose logs -f ip-beacon-server
```

**Systemd:**
```bash
journalctl -u ip-beacon-client -f
```

### Health Check

```bash
curl http://localhost:8080/api/ips
```

## 🤝 Future Enhancements

- [ ] Mobile client app (iOS/Android)
- [ ] Email/webhook notifications for new IPs
- [ ] Geographic IP filtering
- [ ] Multi-server federation
- [ ] Prometheus metrics
- [ ] Grafana dashboard
- [ ] API key authentication
- [ ] Token usage limits

## 📄 License

MIT License - See LICENSE file for details

## 🙏 Contributing

Contributions welcome! Please open an issue or PR.

## ❓ FAQ

**Q: How do I set up a new client?**
A: Just run `ip-beacon-client` and visit `http://localhost:8081`. The web UI will guide you through setup!

**Q: I lost my registration token, what do I do?**
A: Create a new token from the server web UI. Old tokens cannot be retrieved.

**Q: How often should clients report?**
A: Default is 5 minutes. Adjust based on how quickly you need to react to IP changes vs. server load.

**Q: What happens if a client goes offline?**
A: Their IP expires after the configured time (default: 15 minutes) and they lose access.

**Q: Can multiple devices share an IP?**
A: Yes! Multiple devices can report the same IP (home network scenario).

**Q: Do I need to manually register devices?**
A: No! With registration tokens, devices auto-register through the web UI.

**Q: How do I reconfigure a client?**
A: Visit `http://localhost:8081` and click "Reconfigure". The client will exit and you can restart it to set up again.

**Q: Is this better than Cloudflare Tunnel?**
A: Different trade-offs. This gives you full control but requires more setup. Cloudflare is easier but creates dependency.

**Q: Can I use this for mobile devices?**
A: Not yet, but a mobile client is planned. For now, use it for always-on devices (Pi, laptop, etc.).

## 📞 Support

Open an issue on GitHub for questions or problems.
