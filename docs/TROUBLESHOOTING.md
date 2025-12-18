# Troubleshooting Guide

Common issues and solutions for IP Beacon.

## Server Issues

### Server Won't Start

**Symptom:** Server exits immediately or won't start

**Solutions:**
```bash
# Check if port is already in use
sudo lsof -i :8080

# Check database permissions
ls -la data/ip-beacon.db
chmod 644 data/ip-beacon.db

# Check Docker logs
docker logs ip-beacon-server

# Try running directly to see error
./bin/ip-beacon-server -db=./data/ip-beacon.db
```

### Database Errors

**Symptom:** "database is locked" or "unable to open database"

**Solutions:**
```bash
# Ensure only one server instance is running
ps aux | grep ip-beacon-server
pkill ip-beacon-server

# Check database file permissions
ls -la data/ip-beacon.db

# Backup and recreate database
cp data/ip-beacon.db data/ip-beacon.db.backup
rm data/ip-beacon.db
# Restart server to recreate
```

### Web UI Not Loading

**Symptom:** Cannot access http://localhost:8080

**Solutions:**
```bash
# Check server is running
curl http://localhost:8080/api/ips

# Check firewall
sudo ufw status
sudo ufw allow 8080/tcp

# Check if bound to correct interface
netstat -tlnp | grep 8080
```

## Client Issues

### Client Can't Connect to Server

**Symptom:** "failed to send report: connection refused"

**Solutions:**
```bash
# Verify server URL in config
cat ~/.ip-beacon/config.json

# Test server connectivity
curl http://your-server:8080/api/ips

# Check network connectivity
ping your-server

# Try with IP instead of hostname
# Edit config.json to use IP address

# Check if firewall blocking
telnet your-server 8080
```

### Invalid Signature Error

**Symptom:** Server returns "401 Unauthorized" or "Invalid signature"

**Solutions:**
```bash
# Verify device is registered
curl http://your-server:8080/api/devices

# Check public key matches
cat ~/.ip-beacon/keys.json
# Compare with registered key on server

# Re-register if needed
ip-beacon-client -init
# Register new public key with server
```

### IP Not Updating

**Symptom:** Client reports successfully but IP not shown in UI

**Solutions:**
```bash
# Check client logs
journalctl -u ip-beacon-client -f  # systemd
docker logs ip-beacon-client -f    # docker

# Verify client is actually running
ps aux | grep ip-beacon-client

# Check last report time
# Should be within last 5 minutes

# Restart client
sudo systemctl restart ip-beacon-client

# Check server logs
docker logs ip-beacon-server -f
```

### Client Won't Start as Service

**Symptom:** systemd service fails to start

**Solutions:**
```bash
# Check service status
sudo systemctl status ip-beacon-client

# View detailed logs
sudo journalctl -u ip-beacon-client -n 50

# Verify binary location
which ip-beacon-client
ls -la /usr/local/bin/ip-beacon-client

# Check config directory permissions
ls -la ~/.ip-beacon/

# Run manually to see error
ip-beacon-client

# Fix permissions if needed
chmod 600 ~/.ip-beacon/keys.json
chmod 600 ~/.ip-beacon/config.json
```

## Traefik Integration Issues

### Always Getting 403 Forbidden

**Symptom:** Protected services return 403 even with whitelisted IP

**Solutions:**
```bash
# Check your current IP
curl https://api.ipify.org

# Verify it's in whitelist
curl http://your-server:8080/api/ips

# Check Traefik can reach beacon server
docker exec traefik wget -O- http://ip-beacon-server:8080/api/check

# Verify ForwardAuth middleware is active
docker exec traefik cat /etc/traefik/traefik.yml

# Check Traefik logs
docker logs traefik -f

# Test auth endpoint directly
curl -H "X-Forwarded-For: YOUR_IP" http://your-server:8080/api/check
```

### 502 Bad Gateway from Traefik

**Symptom:** Traefik returns 502 when accessing protected service

**Solutions:**
```bash
# Verify beacon server is running
docker ps | grep ip-beacon-server

# Check beacon server is responding
curl http://ip-beacon-server:8080/api/check

# Ensure servers are on same Docker network
docker network inspect bridge

# Check Traefik config
docker logs traefik | grep -i beacon
```

### IP Not Being Forwarded Correctly

**Symptom:** Auth always fails or uses wrong IP

**Solutions:**
```yaml
# Ensure trustForwardHeader is set in Traefik labels:
- "traefik.http.middlewares.ip-whitelist.forwardauth.trustForwardHeader=true"

# For nginx:
proxy_set_header X-Forwarded-For $remote_addr;

# Check what IP the server sees
curl -v http://your-server:8080/api/check
# Look at response headers
```

## Network Issues

### Can't Get Public IP

**Symptom:** Client reports "failed to get public IP"

**Solutions:**
```bash
# Test manually
curl https://api.ipify.org
curl https://icanhazip.com
curl https://ifconfig.me/ip

# Check network connectivity
ping 8.8.8.8

# If behind firewall, ensure outbound HTTPS is allowed

# Alternative: use custom IP detection service
# Edit client code to use your preferred service
```

### Behind NAT/Proxy

**Symptom:** Wrong IP being reported

**Solutions:**
- If behind corporate proxy, ensure proxy allows outbound HTTPS
- If behind NAT, the public IP (not local IP) will be reported - this is correct
- Multiple devices behind same NAT will report same IP - this is expected

## Docker Issues

### Container Exits Immediately

**Solutions:**
```bash
# Check logs for errors
docker logs ip-beacon-server
docker logs ip-beacon-client

# Run container interactively
docker run -it --rm ip-beacon-client /bin/sh

# Verify mounts
docker inspect ip-beacon-client | jq '.[0].Mounts'
```

### Volume Permission Issues

**Solutions:**
```bash
# Check volume ownership
ls -la data/
ls -la client-config/

# Fix permissions
sudo chown -R $(id -u):$(id -g) data/
sudo chown -R $(id -u):$(id -g) client-config/

# If still failing, run with user flag
docker run -u $(id -u):$(id -g) ...
```

## Performance Issues

### Server Running Slow

**Solutions:**
```bash
# Check database size
ls -lh data/ip-beacon.db

# Check for orphaned connections
sqlite3 data/ip-beacon.db "SELECT COUNT(*) FROM active_ips;"

# Restart server
docker-compose restart ip-beacon-server

# Monitor resources
docker stats ip-beacon-server
```

### Too Many Failed Auth Attempts

**Symptom:** High load on server from auth checks

**Solutions:**
- Implement caching in Traefik/nginx (see docs)
- Increase expiration time if clients check in reliably
- Use rate limiting

## Security Issues

### Unauthorized Device Registrations

**Symptom:** Unknown devices in the system

**Solutions:**
```bash
# List all devices
curl http://your-server:8080/api/devices

# Remove unauthorized device
curl -X DELETE http://your-server:8080/api/devices/DEVICE_ID

# Change server to require admin approval
# (not implemented yet, but could be added)
```

### Keys Compromised

**Solutions:**
```bash
# On client: regenerate keys
rm ~/.ip-beacon/keys.json
ip-beacon-client -init

# On server: remove old device
curl -X DELETE http://your-server:8080/api/devices/OLD_DEVICE_ID

# Register new public key
curl -X POST http://your-server:8080/api/register ...
```

## Debugging Tools

### Check System Status

```bash
# Run test script
./test.sh http://your-server:8080

# Manual checks
curl http://your-server:8080/api/ips
curl http://your-server:8080/api/devices
curl http://your-server:8080/api/check?ip=1.2.3.4
```

### View Logs

```bash
# Server (Docker)
docker logs ip-beacon-server -f --tail 100

# Client (systemd)
journalctl -u ip-beacon-client -f -n 100

# Client (Docker)
docker logs ip-beacon-client -f --tail 100

# Traefik
docker logs traefik -f | grep -i beacon
```

### Database Inspection

```bash
# Connect to database
sqlite3 data/ip-beacon.db

# View devices
.mode column
.headers on
SELECT * FROM devices;

# View active IPs
SELECT ai.*, d.name FROM active_ips ai JOIN devices d ON ai.device_id = d.id;

# Check for expired IPs
SELECT * FROM active_ips WHERE last_seen < datetime('now', '-15 minutes');
```

## Getting Help

If none of these solutions work:

1. **Run the test script:** `./test.sh http://your-server:8080`
2. **Collect logs:**
   ```bash
   docker logs ip-beacon-server > server.log
   journalctl -u ip-beacon-client -n 100 > client.log
   ```
3. **Check versions:** Ensure you're running latest version
4. **Open GitHub issue:** Include logs and system info

## Common Gotchas

1. **Time sync issues:** Ensure client and server clocks are synchronized (use NTP)
2. **Firewall rules:** Both server port (8080) and client outbound HTTPS must be allowed
3. **Docker networking:** Ensure containers can reach each other
4. **Case sensitivity:** Device IDs and keys are case-sensitive
5. **JSON format:** Config files must be valid JSON (use `jq` to validate)

## Quick Diagnostics

Run this one-liner to get system status:

```bash
echo "Server:" && curl -s http://localhost:8080/api/ips | jq && \
echo "Devices:" && curl -s http://localhost:8080/api/devices | jq && \
echo "Client:" && systemctl status ip-beacon-client
```
