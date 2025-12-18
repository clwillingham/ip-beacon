# Build & Verification Instructions

## Prerequisites

- Go 1.21 or higher: https://golang.org/dl/
- Git (optional, for version control)
- SQLite3 (for server)

## Quick Build Test

```bash
# Extract the zip
unzip ip-beacon.zip
cd ip-beacon

# Download dependencies (this will verify go.sum)
go mod download

# Alternative: use go mod tidy to download and update go.sum
# go mod tidy

# Build server
cd server
go build -o ../bin/ip-beacon-server .
cd ..

# Build client  
cd client
go build -o ../bin/ip-beacon-client .
cd ..

# Verify binaries were created
ls -lh bin/
```

If both binaries compile without errors, the code is working! 🎉

## Quick Functionality Test

### 1. Start the Server

```bash
# Create data directory
mkdir -p data

# Start server
./bin/ip-beacon-server -db=./data/ip-beacon.db -port=8080

# In another terminal, test it's running
curl http://localhost:8080/api/ips
# Should return: []

# Open web UI
open http://localhost:8080
```

### 2. Initialize a Client

```bash
# In another terminal
./bin/ip-beacon-client -init

# This creates ~/.ip-beacon/ with:
# - config.json (configuration)
# - keys.json (Ed25519 keypair)

# Note the Device ID and Public Key from the output
```

### 3. Register the Client

```bash
# Copy the Device ID and Public Key from step 2
# Replace DEVICE_ID and PUBLIC_KEY below

curl -X POST http://localhost:8080/api/register \
  -H "Content-Type: application/json" \
  -d '{
    "device_id": "DEVICE_ID",
    "public_key": "PUBLIC_KEY",
    "name": "Test Client"
  }'
```

### 4. Start the Client

```bash
# Edit config to use localhost
nano ~/.ip-beacon/config.json
# Change server_url to: "http://localhost:8080"

# Start client
./bin/ip-beacon-client

# You should see:
# IP reported successfully: YOUR_PUBLIC_IP
```

### 5. Verify It Works

```bash
# Check active IPs
curl http://localhost:8080/api/ips

# Should show your client's IP!

# Test the check endpoint
curl "http://localhost:8080/api/check?ip=YOUR_PUBLIC_IP"

# Should return: {"allowed":true,...}

# Try an unknown IP
curl "http://localhost:8080/api/check?ip=1.2.3.4"

# Should return: {"allowed":false}
```

## Build for Multiple Platforms

```bash
# Use the Makefile
make build-all

# This creates binaries for:
# - Linux (amd64, arm64)
# - macOS (amd64, arm64)  
# - Windows (amd64)
# - Server (Linux amd64)
```

## Docker Build Test

```bash
# Build Docker images
docker build -f Dockerfile.server -t ip-beacon-server:latest .
docker build -f Dockerfile.client -t ip-beacon-client:latest .

# Start with Docker Compose
docker-compose up -d

# Test
curl http://localhost:8080/api/ips
```

## Common Build Issues

### "go: command not found"
- Install Go: https://golang.org/dl/
- Or use your package manager: `sudo apt install golang-go`

### "github.com/mattn/go-sqlite3: build constraints exclude all Go files"
- Server requires CGO for SQLite
- Install gcc/build tools: `sudo apt install build-essential`
- Or use Docker to build

### "cannot find package"
- Run: `go mod download`
- Or: `go mod tidy`

### "missing go.sum entry" or "malformed go.sum"
- The go.sum file contains dependency checksums
- If you get this error, run: `go mod tidy`
- This will download dependencies and regenerate go.sum
- Alternatively, delete go.sum and run: `go mod download`

### Client builds but server fails
- Server needs CGO (C compiler) for SQLite
- Client is pure Go and builds anywhere
- For server, either:
  - Install build tools (`build-essential` on Linux, Xcode on Mac)
  - Build in Docker (already has build tools)

## Troubleshooting After Build

If everything builds but doesn't work:

```bash
# Run the test script
./test.sh http://localhost:8080

# Check server logs
./bin/ip-beacon-server -db=./data/ip-beacon.db -port=8080

# Check client logs  
./bin/ip-beacon-client

# Verify database
sqlite3 data/ip-beacon.db "SELECT * FROM devices;"
```

## Next Steps

Once you've verified it works:

1. Read **QUICKSTART.md** for deployment
2. Read **docs/TRAEFIK.md** for integration
3. Read **docs/TROUBLESHOOTING.md** for common issues

## Questions?

The code is well-commented. Key files:
- `server/main.go` - HTTP handlers and API
- `server/database.go` - SQLite operations
- `client/main.go` - IP reporting logic
- `shared/crypto/crypto.go` - Ed25519 signing/verification

Happy building! 🚀
