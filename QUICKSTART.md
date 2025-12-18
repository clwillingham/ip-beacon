# Quick Start Guide

Get IP Beacon running in 5 minutes!

## Server Setup (One-time)

```bash
# 1. Clone and start server
git clone https://github.com/clwillingham/ip-beacon.git
cd ip-beacon
docker-compose up -d ip-beacon-server

# 2. Verify server is running
curl http://localhost:8080/api/ips
# Should return: []

# 3. Access web UI
open http://localhost:8080
```

## Client Setup (For each device/location)

```bash
# 1. Download and install client
wget https://github.com/clwillingham/ip-beacon/releases/latest/download/ip-beacon-client-linux-amd64
chmod +x ip-beacon-client-linux-amd64
sudo mv ip-beacon-client-linux-amd64 /usr/local/bin/ip-beacon-client

# 2. Initialize client
ip-beacon-client -init

# 3. Copy the output (Device ID and Public Key)

# 4. Edit config
nano ~/.ip-beacon/config.json
# Change server_url to your server's address

# 5. Register device on server
curl -X POST http://your-server:8080/api/register \
  -H "Content-Type: application/json" \
  -d '{
    "device_id": "PASTE_DEVICE_ID_HERE",
    "public_key": "PASTE_PUBLIC_KEY_HERE",
    "name": "my-laptop"
  }'

# 6. Start client
ip-beacon-client
# You should see: "IP reported successfully: x.x.x.x"

# 7. Make it permanent (Linux)
sudo systemctl enable ip-beacon-client
sudo systemctl start ip-beacon-client
```

## Traefik Integration (Protect your services)

Add to your docker-compose.yml:

```yaml
services:
  your-app:
    image: your-app
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.app.rule=Host(`yourdomain.com`)"
      - "traefik.http.routers.app.middlewares=ip-whitelist"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.trustForwardHeader=true"
```

Done! Only IPs from registered devices can access your service.

## Troubleshooting

**Client can't connect to server:**
```bash
# Check server is accessible
curl http://your-server:8080/api/ips

# Check client config
cat ~/.ip-beacon/config.json
```

**Server shows 401 Unauthorized:**
```bash
# Device might not be registered
curl http://your-server:8080/api/devices

# Re-register if needed
```

**IP not updating:**
```bash
# Check client is running
ps aux | grep ip-beacon-client

# Check client logs
journalctl -u ip-beacon-client -f
```

## What's Next?

- Set up multiple clients for different locations
- Configure Traefik to protect your services
- Monitor the web UI at http://your-server:8080
- Set up HTTPS with Let's Encrypt (included in docker-compose.yml)

For full documentation, see [README.md](README.md).
