# Nginx Integration with IP Beacon

While Traefik is recommended, you can also use nginx with the auth_request module.

## Prerequisites

Nginx must be compiled with `http_auth_request_module`. Check with:
```bash
nginx -V 2>&1 | grep -o http_auth_request_module
```

## Basic Configuration

```nginx
# /etc/nginx/conf.d/ip-beacon.conf

# Upstream for IP Beacon server
upstream ip_beacon {
    server localhost:8080;
}

# Auth endpoint
location = /auth {
    internal;
    proxy_pass http://ip_beacon/api/check;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header X-Original-URI $request_uri;
    proxy_set_header X-Forwarded-For $remote_addr;
}

# Protected service
server {
    listen 443 ssl http2;
    server_name myapp.example.com;

    ssl_certificate /etc/letsencrypt/live/myapp.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/myapp.example.com/privkey.pem;

    location / {
        # Check IP whitelist
        auth_request /auth;
        
        # Pass auth info to backend (optional)
        auth_request_set $device_id $upstream_http_x_device_id;
        auth_request_set $device_name $upstream_http_x_device_name;
        proxy_set_header X-Device-Id $device_id;
        proxy_set_header X-Device-Name $device_name;
        
        # Proxy to your app
        proxy_pass http://localhost:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
    
    # Custom error page for forbidden IPs
    error_page 403 /403.html;
    location = /403.html {
        internal;
        root /usr/share/nginx/html;
        default_type text/html;
        return 403 '<html><body><h1>Access Denied</h1><p>Your IP is not whitelisted.</p></body></html>';
    }
}
```

## Multiple Protected Services

```nginx
# IP Beacon upstream
upstream ip_beacon {
    server localhost:8080;
}

# Auth endpoint (shared)
location = /auth {
    internal;
    proxy_pass http://ip_beacon/api/check;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header X-Forwarded-For $remote_addr;
}

# Service 1
server {
    listen 443 ssl;
    server_name app1.example.com;
    
    ssl_certificate /etc/letsencrypt/live/app1.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/app1.example.com/privkey.pem;

    location / {
        auth_request /auth;
        proxy_pass http://localhost:3001;
    }
}

# Service 2
server {
    listen 443 ssl;
    server_name app2.example.com;
    
    ssl_certificate /etc/letsencrypt/live/app2.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/app2.example.com/privkey.pem;

    location / {
        auth_request /auth;
        proxy_pass http://localhost:3002;
    }
}
```

## Selective Path Protection

```nginx
server {
    listen 443 ssl;
    server_name myapp.example.com;

    ssl_certificate /etc/letsencrypt/live/myapp.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/myapp.example.com/privkey.pem;

    # Public paths - no IP check
    location /public {
        proxy_pass http://localhost:3000;
    }
    
    # API - public
    location /api/public {
        proxy_pass http://localhost:3000;
    }

    # Admin panel - IP protected
    location /admin {
        auth_request /auth;
        proxy_pass http://localhost:3000;
    }
    
    # Private API - IP protected
    location /api {
        auth_request /auth;
        proxy_pass http://localhost:3000;
    }
    
    # Root - protected by default
    location / {
        auth_request /auth;
        proxy_pass http://localhost:3000;
    }
}
```

## With Rate Limiting

```nginx
# Define rate limit zone
limit_req_zone $binary_remote_addr zone=mylimit:10m rate=10r/s;

server {
    listen 443 ssl;
    server_name myapp.example.com;

    location / {
        # IP whitelist check
        auth_request /auth;
        
        # Rate limiting
        limit_req zone=mylimit burst=20 nodelay;
        
        proxy_pass http://localhost:3000;
    }
}
```

## Docker Compose with Nginx

```yaml
version: '3.8'

services:
  nginx:
    image: nginx:alpine
    container_name: nginx
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./nginx.conf:/etc/nginx/nginx.conf:ro
      - ./conf.d:/etc/nginx/conf.d:ro
      - ./ssl:/etc/letsencrypt:ro
    depends_on:
      - ip-beacon-server

  ip-beacon-server:
    image: ip-beacon-server:latest
    container_name: ip-beacon-server
    restart: unless-stopped
    volumes:
      - ./data:/data

  myapp:
    image: myapp:latest
    container_name: myapp
```

## Complete Production Example

```nginx
# /etc/nginx/nginx.conf

user nginx;
worker_processes auto;
error_log /var/log/nginx/error.log warn;
pid /var/run/nginx.pid;

events {
    worker_connections 1024;
}

http {
    include /etc/nginx/mime.types;
    default_type application/octet-stream;

    log_format main '$remote_addr - $remote_user [$time_local] "$request" '
                    '$status $body_bytes_sent "$http_referer" '
                    '"$http_user_agent" "$http_x_forwarded_for"';

    access_log /var/log/nginx/access.log main;

    sendfile on;
    tcp_nopush on;
    keepalive_timeout 65;
    gzip on;

    # IP Beacon upstream
    upstream ip_beacon {
        server ip-beacon-server:8080;
    }

    # Rate limiting
    limit_req_zone $binary_remote_addr zone=general:10m rate=10r/s;
    limit_req_zone $binary_remote_addr zone=api:10m rate=100r/s;

    # SSL settings
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers HIGH:!aNULL:!MD5;
    ssl_prefer_server_ciphers on;
    ssl_session_cache shared:SSL:10m;
    ssl_session_timeout 10m;

    # Include site configs
    include /etc/nginx/conf.d/*.conf;
}
```

```nginx
# /etc/nginx/conf.d/default.conf

# Auth endpoint
location = /auth {
    internal;
    proxy_pass http://ip_beacon/api/check;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header X-Forwarded-For $remote_addr;
}

# HTTP redirect
server {
    listen 80;
    server_name myapp.example.com;
    return 301 https://$server_name$request_uri;
}

# HTTPS
server {
    listen 443 ssl http2;
    server_name myapp.example.com;

    ssl_certificate /etc/letsencrypt/live/myapp.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/myapp.example.com/privkey.pem;

    # Security headers
    add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;
    add_header X-Frame-Options "SAMEORIGIN" always;
    add_header X-Content-Type-Options "nosniff" always;
    add_header X-XSS-Protection "1; mode=block" always;

    location / {
        auth_request /auth;
        auth_request_set $device_id $upstream_http_x_device_id;
        auth_request_set $device_name $upstream_http_x_device_name;
        
        limit_req zone=general burst=20 nodelay;
        
        proxy_pass http://myapp:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Device-Id $device_id;
        proxy_set_header X-Device-Name $device_name;
    }

    error_page 403 /403.html;
    location = /403.html {
        internal;
        default_type text/html;
        return 403 '<html><head><title>Access Denied</title></head><body style="font-family: Arial, sans-serif; text-align: center; padding: 50px;"><h1>🔒 Access Denied</h1><p>Your IP address is not whitelisted.</p><p>If you believe this is an error, please contact the administrator.</p></body></html>';
    }
}
```

## Testing

```bash
# Test auth endpoint directly
curl -H "X-Forwarded-For: 1.2.3.4" http://localhost:8080/api/check

# Test through nginx (should get 403 if not whitelisted)
curl -v https://myapp.example.com/

# Check nginx logs
tail -f /var/log/nginx/access.log
tail -f /var/log/nginx/error.log
```

## Troubleshooting

1. **"unknown directive auth_request"**
   - Module not compiled in. Rebuild nginx with `--with-http_auth_request_module`
   - Or use nginx from official repo which includes it

2. **Always getting 403**
   - Check IP Beacon server: `curl http://localhost:8080/api/ips`
   - Verify nginx can reach beacon: `docker exec nginx wget -O- http://ip-beacon-server:8080/api/check`

3. **502 Bad Gateway on auth**
   - IP Beacon server not running
   - Wrong upstream address

4. **Auth not working**
   - Make sure auth endpoint is marked `internal`
   - Check X-Forwarded-For is being set correctly

## Performance Notes

- auth_request makes a subrequest for every request
- Consider caching with `auth_request_set` and `proxy_cache`
- For high-traffic sites, implement caching:

```nginx
# Cache auth responses for 1 minute
proxy_cache_path /var/cache/nginx/auth levels=1:2 keys_zone=auth_cache:10m max_size=100m inactive=1m;

location = /auth {
    internal;
    proxy_pass http://ip_beacon/api/check;
    proxy_cache auth_cache;
    proxy_cache_key "$remote_addr";
    proxy_cache_valid 200 1m;
    proxy_cache_valid 403 10s;
}
```

This caches successful auth for 1 minute and failed auth for 10 seconds per IP.
