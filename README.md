# IP Beacon - Dynamic IP Whitelist System

A self-hosted, distributed IP whitelist system with client beacons that report their IP addresses to a central server. Perfect for controlling access to your home server without depending on third-party services like Cloudflare.

## 🎯 Features

- **Ed25519 Cryptographic Authentication** - Clients sign their IP reports, server verifies signatures
- **Dynamic IP Support** - Clients report IP changes every 5 minutes (configurable)
- **Automatic Expiration** - IPs expire if clients don't check in (default: 15 minutes)
- **Web Management UI** - View active IPs and manage devices
- **Traefik Integration** - ForwardAuth middleware for seamless reverse proxy integration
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

### Server Setup

#### Option 1: Docker Compose (Recommended)

```bash
# Clone the repository
git clone https://github.com/clwillingham/ip-beacon.git
cd ip-beacon

# Start the server
docker-compose up -d ip-beacon-server

# Server is now running on http://localhost:8080
```

#### Option 2: Build from Source

```bash
# Install dependencies
go mod download

# Build server
make server

# Run server
./bin/ip-beacon-server -db=./data/ip-beacon.db -port=8080
```

### Client Setup

#### Step 1: Build/Install Client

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

#### Step 2: Initialize Client

```bash
# Initialize client (generates keys and config)
ip-beacon-client -init

# Output:
# ✓ Client initialized successfully!
# 
# Next steps:
# 1. Edit config: /home/user/.ip-beacon/config.json
#    - Update server_url to your server's address
# 
# 2. Send your public key to the server administrator:
#    Device ID: device-1234567890
#    Device Name: my-laptop
#    Public Key: XYZ...
```

#### Step 3: Edit Configuration

```bash
nano ~/.ip-beacon/config.json
```

```json
{
  "server_url": "https://your-server.com",
  "device_id": "device-1234567890",
  "device_name": "my-laptop",
  "interval_minutes": 5
}
```

#### Step 4: Register Device with Server

On the server, register the client's public key:

```bash
curl -X POST http://localhost:8080/api/register \
  -H "Content-Type: application/json" \
  -d '{
    "device_id": "device-1234567890",
    "public_key": "XYZ...",
    "name": "my-laptop"
  }'
```

#### Step 5: Start Client

**Run manually:**
```bash
ip-beacon-client
```

**Run as systemd service (Linux):**
```bash
sudo cp systemd/ip-beacon-client.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable ip-beacon-client
sudo systemctl start ip-beacon-client
sudo systemctl status ip-beacon-client
```

**Run in Docker:**
```bash
docker run -d \
  --name ip-beacon-client \
  -v ~/.ip-beacon:/config \
  --restart unless-stopped \
  ip-beacon-client:latest
```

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

## 🖥️ Management UI

Access the web interface at: `http://your-server:8080`

Features:
- View all active IPs with last-seen timestamps
- Manage registered devices
- See device status (active/inactive)
- Revoke device access

## 📡 API Endpoints

### Server Endpoints

#### Register Device
```bash
POST /api/register
{
  "device_id": "device-123",
  "public_key": "base64-encoded-key",
  "name": "Device Name"
}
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

Response:
{
  "allowed": true,
  "device_id": "device-123",
  "device_name": "my-laptop",
  "last_seen": "2024-01-01T12:00:00Z"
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

## ⚙️ Configuration

### Server Configuration

```bash
./ip-beacon-server \
  -db=/path/to/database.db \
  -port=8080 \
  -expiration=15  # Minutes until IP expires
```

### Client Configuration

Located at `~/.ip-beacon/config.json`:

```json
{
  "server_url": "https://your-server.com",
  "device_id": "unique-device-id",
  "device_name": "friendly-name",
  "interval_minutes": 5
}
```

## 🔒 Security Considerations

1. **Not Foolproof** - VPNs bypass IP-based restrictions
2. **Defense in Depth** - Use alongside authentication (SSO, 2FA)
3. **HTTPS** - Always use HTTPS for the server in production
4. **Key Protection** - Client private keys should be kept secure
5. **Regular Updates** - Keep both client and server updated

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
make run-server

# Initialize client
make init-client

# Run client locally
make run-client

# Run tests
make test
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
- [ ] Rate limiting on API endpoints
- [ ] Multi-server federation
- [ ] Prometheus metrics
- [ ] Grafana dashboard

## 📄 License

MIT License - See LICENSE file for details

## 🙏 Contributing

Contributions welcome! Please open an issue or PR.

## ❓ FAQ

**Q: How often should clients report?**
A: Default is 5 minutes. Adjust based on how quickly you need to react to IP changes vs. server load.

**Q: What happens if a client goes offline?**
A: Their IP expires after the configured time (default: 15 minutes) and they lose access.

**Q: Can multiple devices share an IP?**
A: Yes! Multiple devices can report the same IP (home network scenario).

**Q: Is this better than Cloudflare Tunnel?**
A: Different trade-offs. This gives you full control but requires more setup. Cloudflare is easier but creates dependency.

**Q: Can I use this for mobile devices?**
A: Not yet, but a mobile client is planned. For now, use it for always-on devices (Pi, laptop, etc.).

## 📞 Support

Open an issue on GitHub for questions or problems.
