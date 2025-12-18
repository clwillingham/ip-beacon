#!/bin/bash

set -e

# IP Beacon Client Installation Script
# Supports Linux (amd64, arm64) and macOS (amd64, arm64)

VERSION="latest"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="$HOME/.ip-beacon"
BINARY_NAME="ip-beacon-client"

echo "IP Beacon Client Installer"
echo "=========================="
echo ""

# Detect OS and architecture
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)

case $ARCH in
    x86_64)
        ARCH="amd64"
        ;;
    aarch64|arm64)
        ARCH="arm64"
        ;;
    *)
        echo "Unsupported architecture: $ARCH"
        exit 1
        ;;
esac

case $OS in
    linux|darwin)
        ;;
    *)
        echo "Unsupported OS: $OS"
        echo "Please use Windows Subsystem for Linux (WSL) or install manually"
        exit 1
        ;;
esac

PLATFORM="${OS}-${ARCH}"
echo "Detected platform: $PLATFORM"
echo ""

# Check if Go is installed (for building from source)
if command -v go &> /dev/null; then
    echo "Go is installed, building from source..."
    
    # Build from source
    cd client
    CGO_ENABLED=0 go build -o "$BINARY_NAME" .
    
    echo "Installing to $INSTALL_DIR..."
    sudo mv "$BINARY_NAME" "$INSTALL_DIR/"
    sudo chmod +x "$INSTALL_DIR/$BINARY_NAME"
else
    echo "Go not found. Please install Go or download pre-built binary."
    echo "Visit: https://golang.org/dl/"
    exit 1
fi

echo ""
echo "✓ Client installed successfully!"
echo ""
echo "Next steps:"
echo "1. Initialize the client:"
echo "   $BINARY_NAME -init"
echo ""
echo "2. Edit the configuration:"
echo "   nano $CONFIG_DIR/config.json"
echo ""
echo "3. Register your device with the server administrator"
echo ""
echo "4. Start the client:"
echo "   $BINARY_NAME"
echo ""

# Ask if user wants to set up systemd service
if [ "$OS" = "linux" ]; then
    echo ""
    read -p "Would you like to install systemd service? (y/N) " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        sudo cp systemd/ip-beacon-client.service /etc/systemd/system/
        sudo systemctl daemon-reload
        echo "✓ Systemd service installed"
        echo ""
        echo "To enable and start:"
        echo "  sudo systemctl enable ip-beacon-client"
        echo "  sudo systemctl start ip-beacon-client"
        echo ""
        echo "To view logs:"
        echo "  sudo journalctl -u ip-beacon-client -f"
    fi
fi

echo ""
echo "Installation complete!"
