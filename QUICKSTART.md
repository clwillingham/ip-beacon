# Quick Start Guide

Get IP Beacon running in under 5 minutes with the new web-based setup!

## 🚀 Server Setup (One-time)

```bash
# 1. Clone and start server
git clone https://github.com/clwillingham/ip-beacon.git
cd ip-beacon
docker-compose up -d ip-beacon-server

# 2. Verify server is running
curl http://localhost:8080/api/ips
# Should return: []

# 3. Open web UI
open http://localhost:8080
```

## 🎫 Create Registration Token

1. In the server web UI, click the **Tokens** tab
2. Click **Create Token**
3. Enter a name (e.g., "my-laptop")
4. Click **Create**
5. **Copy the full token** - it looks like: `token-xxxxx:yyy...`
6. ⚠️ **Important:** Save it now - you won't see it again!

## 💻 Client Setup (For each device/location)

### Step 1: Install Client

```bash
# Download and install
wget https://github.com/clwillingham/ip-beacon/releases/latest/download/ip-beacon-client-linux-amd64
chmod +x ip-beacon-client-linux-amd64
sudo mv ip-beacon-client-linux-amd64 /usr/local/bin/ip-beacon-client
```

### Step 2: Run Client & Complete Web Setup

```bash
# Start the client
ip-beacon-client

# You'll see:
# Client not configured. Starting web setup interface...
# Visit http://localhost:8081 to configure
# Waiting for setup to complete...
```

### Step 3: Open Setup Page

Open your browser to `http://localhost:8081` and fill in:

- **Server URL**: `http://your-server:8080` (or your actual server URL)
- **Registration Token**: Paste the token you copied earlier
- **Device Name**: Give it a friendly name (pre-filled with hostname)
- **Config Directory**: Leave default (`~/.ip-beacon`)
- **Report Interval**: Leave default (5 minutes)

Click **Setup Client** and you're done!

The client will:
- ✅ Generate keys automatically
- ✅ Register with the server
- ✅ Start reporting your IP immediately

You should see in the terminal:
```
Setup completed successfully!
IP Beacon Client started
Device: my-laptop (device-xxxxx)
IP reported successfully: x.x.x.x
```

### Step 4: Make it Permanent (Optional)

**Linux (systemd):**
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

## 📊 Monitor Your Client

Visit `http://localhost:8081` anytime to see:
- ✅ Connection status (connected/disconnected)
- 📍 Current public IP
- 🕐 Last report time
- 📊 Device info

The dashboard auto-refreshes every 30 seconds!

## 🛡️ Traefik Integration (Protect your services)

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

## 🔧 Troubleshooting

**I lost my registration token:**
- Create a new one from the server web UI (Tokens tab)
- Old tokens cannot be retrieved (security feature)

**Client web UI won't open:**
```bash
# Check if client is running
ps aux | grep ip-beacon-client

# Try custom port
ip-beacon-client -webui-port=8082
```

**Client can't connect to server:**
```bash
# Verify server is accessible
curl http://your-server:8080/api/ips

# Check firewall allows port 8080
```

**Want to reconfigure?**
- Visit `http://localhost:8081`
- Click "Reconfigure" button
- Restart client and setup again

**IP not updating:**
```bash
# Check client status at http://localhost:8081
# Or view logs:
journalctl -u ip-beacon-client -f
```

**Registration failed:**
- Make sure you copied the FULL token (token-xxxxx:yyy...)
- Tokens are one-time use - create a new one if needed
- Check server URL is correct and accessible

## 🎉 What's Next?

- Set up clients on multiple devices/locations (just create more tokens!)
- Configure Traefik to protect your services
- Monitor everything from the server web UI at `http://your-server:8080`
- Check client status anytime at `http://localhost:8081`
- Set up HTTPS with Let's Encrypt (see docs/NGINX.md or docs/TRAEFIK.md)

## 💡 Key Features You Just Enabled

- ✅ **Secure Token Registration** - Tokens are hashed and one-time use
- ✅ **Web-Based Setup** - No command line config editing needed
- ✅ **Auto-Registration** - Clients register themselves
- ✅ **Live Status** - Real-time monitoring dashboard
- ✅ **Rate Limited** - Protection against brute force
- ✅ **No Manual Keys** - Automatic Ed25519 key generation

For full documentation, see [README.md](README.md).
