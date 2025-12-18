# Traefik Integration Examples

This document shows various ways to integrate IP Beacon with Traefik.

## Method 1: Docker Labels (Recommended)

Add these labels to any service you want to protect:

```yaml
version: '3.8'

services:
  # Your protected service
  myapp:
    image: myapp:latest
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.myapp.rule=Host(`myapp.example.com`)"
      - "traefik.http.routers.myapp.entrypoints=websecure"
      - "traefik.http.routers.myapp.tls.certresolver=letsencrypt"
      
      # IP Whitelist Protection
      - "traefik.http.routers.myapp.middlewares=ip-whitelist"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.trustForwardHeader=true"

  # Traefik
  traefik:
    image: traefik:v2.10
    command:
      - "--api.insecure=true"
      - "--providers.docker=true"
      - "--providers.docker.exposedbydefault=false"
      - "--entrypoints.web.address=:80"
      - "--entrypoints.websecure.address=:443"
      - "--certificatesresolvers.letsencrypt.acme.tlschallenge=true"
      - "--certificatesresolvers.letsencrypt.acme.email=admin@example.com"
      - "--certificatesresolvers.letsencrypt.acme.storage=/letsencrypt/acme.json"
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - "/var/run/docker.sock:/var/run/docker.sock:ro"
      - "./letsencrypt:/letsencrypt"

  # IP Beacon Server
  ip-beacon-server:
    image: ip-beacon-server:latest
    volumes:
      - ./data:/data
```

## Method 2: File Configuration

Create `traefik-dynamic.yml`:

```yaml
http:
  middlewares:
    ip-whitelist:
      forwardAuth:
        address: "http://ip-beacon-server:8080/api/check"
        trustForwardHeader: true
        authResponseHeaders:
          - "X-Device-Id"
          - "X-Device-Name"

  routers:
    myapp:
      rule: "Host(`myapp.example.com`)"
      entryPoints:
        - websecure
      middlewares:
        - ip-whitelist
      service: myapp-service
      tls:
        certResolver: letsencrypt

  services:
    myapp-service:
      loadBalancer:
        servers:
          - url: "http://myapp:8080"
```

Add to Traefik command:
```yaml
- "--providers.file.filename=/etc/traefik/traefik-dynamic.yml"
```

## Method 3: Multiple Middlewares (IP Whitelist + Rate Limiting)

```yaml
labels:
  - "traefik.enable=true"
  - "traefik.http.routers.myapp.rule=Host(`myapp.example.com`)"
  
  # Chain multiple middlewares
  - "traefik.http.routers.myapp.middlewares=ip-whitelist,rate-limit"
  
  # IP Whitelist
  - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
  - "traefik.http.middlewares.ip-whitelist.forwardauth.trustForwardHeader=true"
  
  # Rate Limiting
  - "traefik.http.middlewares.rate-limit.ratelimit.average=100"
  - "traefik.http.middlewares.rate-limit.ratelimit.burst=50"
```

## Method 4: Per-Service Whitelist Override

If you want different IP restrictions for different services:

```yaml
services:
  # Public service - no IP restriction
  public-app:
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.public.rule=Host(`public.example.com`)"
  
  # Admin panel - IP restricted
  admin-app:
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.admin.rule=Host(`admin.example.com`)"
      - "traefik.http.routers.admin.middlewares=ip-whitelist"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
```

## Method 5: Selective Path Protection

Protect only specific paths:

```yaml
labels:
  - "traefik.enable=true"
  
  # Public routes - no IP restriction
  - "traefik.http.routers.public.rule=Host(`myapp.example.com`) && PathPrefix(`/`)"
  - "traefik.http.routers.public.priority=1"
  
  # Admin routes - IP restricted
  - "traefik.http.routers.admin.rule=Host(`myapp.example.com`) && PathPrefix(`/admin`)"
  - "traefik.http.routers.admin.priority=2"
  - "traefik.http.routers.admin.middlewares=ip-whitelist"
  - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
```

## Debugging

### Check if ForwardAuth is working:

```bash
# Test directly
curl -H "X-Forwarded-For: 1.2.3.4" http://localhost:8080/api/check

# Test through Traefik
curl -v https://myapp.example.com/
# Look for X-Device-Id header in response
```

### View Traefik logs:

```bash
docker logs traefik -f
```

### Common Issues:

1. **"502 Bad Gateway" from Traefik**
   - Check IP Beacon server is running: `docker ps | grep ip-beacon`
   - Check connectivity: `docker exec traefik wget -O- http://ip-beacon-server:8080/api/check`

2. **Always getting 403 Forbidden**
   - Verify your IP is in whitelist: `curl http://your-server:8080/api/ips`
   - Check client is running and reporting
   - Verify `trustForwardHeader: true` is set

3. **"Trust Forward Header" error**
   - Ensure you have `trustForwardHeader: true` in ForwardAuth config
   - This is required for Traefik to pass the real client IP

## Production Tips

1. **Always use HTTPS** for the IP Beacon server if it's exposed to internet
2. **Monitor** the management UI for unexpected IPs
3. **Set up alerts** for new device registrations
4. **Use rate limiting** alongside IP whitelisting
5. **Regular backups** of the SQLite database

## Complete Production Example

```yaml
version: '3.8'

services:
  traefik:
    image: traefik:v2.10
    container_name: traefik
    restart: unless-stopped
    command:
      - "--log.level=INFO"
      - "--accesslog=true"
      - "--api.dashboard=true"
      - "--providers.docker=true"
      - "--providers.docker.exposedbydefault=false"
      - "--entrypoints.web.address=:80"
      - "--entrypoints.websecure.address=:443"
      - "--certificatesresolvers.letsencrypt.acme.tlschallenge=true"
      - "--certificatesresolvers.letsencrypt.acme.email=admin@example.com"
      - "--certificatesresolvers.letsencrypt.acme.storage=/letsencrypt/acme.json"
      # Redirect HTTP to HTTPS
      - "--entrypoints.web.http.redirections.entryPoint.to=websecure"
      - "--entrypoints.web.http.redirections.entryPoint.scheme=https"
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - "/var/run/docker.sock:/var/run/docker.sock:ro"
      - "./letsencrypt:/letsencrypt"
    labels:
      # Traefik dashboard - protected by IP whitelist
      - "traefik.enable=true"
      - "traefik.http.routers.dashboard.rule=Host(`traefik.example.com`)"
      - "traefik.http.routers.dashboard.service=api@internal"
      - "traefik.http.routers.dashboard.middlewares=ip-whitelist"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.address=http://ip-beacon-server:8080/api/check"
      - "traefik.http.middlewares.ip-whitelist.forwardauth.trustForwardHeader=true"

  ip-beacon-server:
    image: ip-beacon-server:latest
    container_name: ip-beacon-server
    restart: unless-stopped
    volumes:
      - ./data:/data
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.beacon.rule=Host(`beacon.example.com`)"
      - "traefik.http.routers.beacon.entrypoints=websecure"
      - "traefik.http.routers.beacon.tls.certresolver=letsencrypt"
      # Management UI protected by IP whitelist
      - "traefik.http.routers.beacon.middlewares=ip-whitelist"

  # Your apps here...
  myapp:
    image: myapp:latest
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.myapp.rule=Host(`app.example.com`)"
      - "traefik.http.routers.myapp.entrypoints=websecure"
      - "traefik.http.routers.myapp.tls.certresolver=letsencrypt"
      - "traefik.http.routers.myapp.middlewares=ip-whitelist"

volumes:
  letsencrypt:
  data:
```

This gives you:
- Automatic HTTPS with Let's Encrypt
- HTTP → HTTPS redirect
- IP whitelist protection on all services
- Protected Traefik dashboard
- Protected IP Beacon management UI
