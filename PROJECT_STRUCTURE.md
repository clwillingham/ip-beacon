# IP Beacon Project Structure

```
ip-beacon/
├── README.md                       # Main documentation
├── QUICKSTART.md                   # Quick start guide
├── LICENSE                         # MIT License
├── Makefile                        # Build automation
├── go.mod                          # Go module definition
├── go.sum                          # Go dependencies
├── .gitignore                      # Git ignore rules
│
├── server/                         # Server application
│   ├── main.go                    # HTTP server & API handlers
│   └── database.go                # Database operations
│
├── client/                         # Client application
│   └── main.go                    # IP reporting daemon
│
├── shared/                         # Shared code
│   ├── models/                    # Data models
│   │   └── models.go
│   └── crypto/                    # Cryptography utilities
│       └── crypto.go
│
├── docs/                          # Documentation
│   ├── TRAEFIK.md                # Traefik integration guide
│   ├── NGINX.md                  # Nginx integration guide
│   └── TROUBLESHOOTING.md        # Troubleshooting guide
│
├── systemd/                       # System service files
│   └── ip-beacon-client.service  # Systemd unit file
│
├── docker-compose.yml             # Server deployment
├── docker-compose.client.yml      # Client deployment
├── Dockerfile.server              # Server container
├── Dockerfile.client              # Client container
│
├── install.sh                     # Installation script
└── test.sh                        # Testing script

Generated after build:
├── bin/                           # Compiled binaries
│   ├── ip-beacon-server
│   ├── ip-beacon-client
│   └── (platform-specific builds)
│
├── data/                          # Server data (created at runtime)
│   └── ip-beacon.db              # SQLite database
│
└── client-config/                 # Client configuration (created at runtime)
    ├── config.json
    └── keys.json
```

## Key Files

### Server Components
- **server/main.go**: HTTP server, API endpoints, web UI
- **server/database.go**: SQLite operations, schema management

### Client Components
- **client/main.go**: IP detection, reporting, key management

### Shared Components
- **shared/models/models.go**: Data structures
- **shared/crypto/crypto.go**: Ed25519 signing/verification

### Configuration
- **docker-compose.yml**: Production server deployment with Traefik
- **docker-compose.client.yml**: Client deployment
- **systemd/ip-beacon-client.service**: Linux service configuration

### Documentation
- **README.md**: Complete documentation
- **QUICKSTART.md**: 5-minute setup guide
- **docs/TRAEFIK.md**: Traefik integration examples
- **docs/NGINX.md**: Nginx integration examples
- **docs/TROUBLESHOOTING.md**: Common issues and solutions

### Scripts
- **Makefile**: Build automation (`make all`, `make build-all`, etc.)
- **install.sh**: Automated client installation
- **test.sh**: System verification

## Build Outputs

After running `make all`:
- `bin/ip-beacon-server`: Server binary (Linux only, requires CGO)
- `bin/ip-beacon-client`: Client binary (cross-platform)

After running `make build-all`:
- `bin/ip-beacon-client-linux-amd64`
- `bin/ip-beacon-client-linux-arm64`
- `bin/ip-beacon-client-darwin-amd64`
- `bin/ip-beacon-client-darwin-arm64`
- `bin/ip-beacon-client-windows-amd64.exe`
- `bin/ip-beacon-server-linux-amd64`

## Runtime Data

### Server
- `data/ip-beacon.db`: SQLite database with devices and active IPs
- `data/ip-beacon.db-shm`, `data/ip-beacon.db-wal`: SQLite temporary files

### Client
- `~/.ip-beacon/config.json`: Client configuration
- `~/.ip-beacon/keys.json`: Ed25519 key pair

## Docker Volumes

When using Docker:
- `./data`: Mounted to `/data` in server container
- `./client-config`: Mounted to `/config` in client container
- `./letsencrypt`: Let's Encrypt certificates for Traefik

## Getting Started

1. **Quick build**: `make all`
2. **Start server**: `make run-server` or `docker-compose up -d`
3. **Initialize client**: `make init-client` or `ip-beacon-client -init`
4. **Run tests**: `./test.sh`

See QUICKSTART.md for detailed instructions.
