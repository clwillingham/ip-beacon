.PHONY: all server client clean docker-server docker-client install-server install-client

# Default target
all: server client

# Build server
server:
	@echo "Building server..."
	cd server && CGO_ENABLED=1 go build -o ../bin/ip-beacon-server .

# Build client
client:
	@echo "Building client..."
	cd client && CGO_ENABLED=0 go build -o ../bin/ip-beacon-client .

# Build for multiple platforms
build-all:
	@echo "Building for multiple platforms..."
	@mkdir -p bin
	# Linux amd64
	cd client && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o ../bin/ip-beacon-client-linux-amd64 .
	# Linux arm64
	cd client && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o ../bin/ip-beacon-client-linux-arm64 .
	# macOS amd64
	cd client && GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o ../bin/ip-beacon-client-darwin-amd64 .
	# macOS arm64
	cd client && GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o ../bin/ip-beacon-client-darwin-arm64 .
	# Windows amd64
	cd client && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o ../bin/ip-beacon-client-windows-amd64.exe .
	# Server (Linux only)
	cd server && GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -o ../bin/ip-beacon-server-linux-amd64 .
	@echo "Binaries built in bin/"

# Build Docker images
docker-server:
	@echo "Building server Docker image..."
	docker build -f Dockerfile.server -t ip-beacon-server:latest .

docker-client:
	@echo "Building client Docker image..."
	docker build -f Dockerfile.client -t ip-beacon-client:latest .

docker-all: docker-server docker-client

# Install binaries to /usr/local/bin (requires sudo)
install-server: server
	@echo "Installing server to /usr/local/bin..."
	sudo cp bin/ip-beacon-server /usr/local/bin/

install-client: client
	@echo "Installing client to /usr/local/bin..."
	sudo cp bin/ip-beacon-client /usr/local/bin/

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf bin/
	cd server && go clean
	cd client && go clean

# Run tests
test:
	@echo "Running tests..."
	go test -v ./...

# Install dependencies
deps:
	@echo "Installing dependencies..."
	go mod download
	go mod tidy

# Run server locally
run-server: server
	@echo "Starting server..."
	./bin/ip-beacon-server -db=./data/ip-beacon.db

# Initialize client locally
init-client: client
	@echo "Initializing client..."
	./bin/ip-beacon-client -init

# Run client locally
run-client: client
	@echo "Starting client..."
	./bin/ip-beacon-client

# Start Docker stack
docker-up:
	docker-compose up -d

# Stop Docker stack
docker-down:
	docker-compose down

# View Docker logs
docker-logs:
	docker-compose logs -f

help:
	@echo "Available targets:"
	@echo "  all           - Build both server and client"
	@echo "  server        - Build server binary"
	@echo "  client        - Build client binary"
	@echo "  build-all     - Build binaries for all platforms"
	@echo "  docker-server - Build server Docker image"
	@echo "  docker-client - Build client Docker image"
	@echo "  docker-all    - Build all Docker images"
	@echo "  install-server - Install server to /usr/local/bin"
	@echo "  install-client - Install client to /usr/local/bin"
	@echo "  clean         - Remove build artifacts"
	@echo "  test          - Run tests"
	@echo "  deps          - Install dependencies"
	@echo "  run-server    - Run server locally"
	@echo "  init-client   - Initialize client"
	@echo "  run-client    - Run client locally"
	@echo "  docker-up     - Start Docker stack"
	@echo "  docker-down   - Stop Docker stack"
	@echo "  docker-logs   - View Docker logs"
