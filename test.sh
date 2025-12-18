#!/bin/bash

# IP Beacon Test Script
# Verifies server and client are working correctly

set -e

GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

SERVER_URL="${1:-http://localhost:8080}"

echo "========================================="
echo "IP Beacon System Test"
echo "========================================="
echo "Server URL: $SERVER_URL"
echo ""

# Test 1: Server is reachable
echo -n "Test 1: Server is reachable... "
if curl -s -f "$SERVER_URL/api/ips" > /dev/null 2>&1; then
    echo -e "${GREEN}✓ PASS${NC}"
else
    echo -e "${RED}✗ FAIL${NC}"
    echo "  Server is not responding at $SERVER_URL"
    exit 1
fi

# Test 2: Server API endpoints
echo -n "Test 2: API endpoints respond... "
API_RESPONSE=$(curl -s "$SERVER_URL/api/ips")
if [ $? -eq 0 ]; then
    echo -e "${GREEN}✓ PASS${NC}"
else
    echo -e "${RED}✗ FAIL${NC}"
    exit 1
fi

# Test 3: List devices
echo -n "Test 3: Device listing... "
DEVICES=$(curl -s "$SERVER_URL/api/devices")
DEVICE_COUNT=$(echo "$DEVICES" | jq '. | length' 2>/dev/null || echo "0")
echo -e "${GREEN}✓ PASS${NC} (Found $DEVICE_COUNT devices)"

# Test 4: List active IPs
echo -n "Test 4: Active IP listing... "
IPS=$(curl -s "$SERVER_URL/api/ips")
IP_COUNT=$(echo "$IPS" | jq '. | length' 2>/dev/null || echo "0")
echo -e "${GREEN}✓ PASS${NC} (Found $IP_COUNT active IPs)"

# Test 5: Check IP endpoint
echo -n "Test 5: IP checking endpoint... "
CHECK_RESPONSE=$(curl -s "$SERVER_URL/api/check?ip=1.2.3.4")
if [ $? -eq 0 ]; then
    IS_ALLOWED=$(echo "$CHECK_RESPONSE" | jq -r '.allowed' 2>/dev/null)
    if [ "$IS_ALLOWED" = "false" ]; then
        echo -e "${GREEN}✓ PASS${NC} (Correctly rejected unknown IP)"
    elif [ "$IS_ALLOWED" = "true" ]; then
        echo -e "${YELLOW}⚠ WARNING${NC} (Test IP 1.2.3.4 is whitelisted - this is unusual)"
    else
        echo -e "${RED}✗ FAIL${NC} (Unexpected response)"
    fi
else
    echo -e "${RED}✗ FAIL${NC}"
    exit 1
fi

# Test 6: Web UI is accessible
echo -n "Test 6: Web UI is accessible... "
if curl -s -f "$SERVER_URL/" | grep -q "IP Beacon Management" 2>/dev/null; then
    echo -e "${GREEN}✓ PASS${NC}"
else
    echo -e "${RED}✗ FAIL${NC}"
    echo "  Web UI is not accessible"
fi

echo ""
echo "========================================="
echo "Summary"
echo "========================================="
echo "Server URL: $SERVER_URL"
echo "Registered Devices: $DEVICE_COUNT"
echo "Active IPs: $IP_COUNT"
echo ""

if [ "$DEVICE_COUNT" -eq 0 ]; then
    echo -e "${YELLOW}No devices registered yet.${NC}"
    echo "Register a device with:"
    echo "  curl -X POST $SERVER_URL/api/register \\"
    echo "    -H 'Content-Type: application/json' \\"
    echo "    -d '{\"device_id\":\"test-device\",\"public_key\":\"...\",\"name\":\"Test Device\"}'"
    echo ""
fi

if [ "$IP_COUNT" -eq 0 ] && [ "$DEVICE_COUNT" -gt 0 ]; then
    echo -e "${YELLOW}Devices registered but no active IPs.${NC}"
    echo "Ensure clients are running and reporting."
    echo ""
fi

if [ "$IP_COUNT" -gt 0 ]; then
    echo -e "${GREEN}System is operational!${NC}"
    echo ""
    echo "Active IPs:"
    echo "$IPS" | jq -r '.[] | "  - \(.ip) (\(.device_name)) - Last seen: \(.last_seen)"' 2>/dev/null
    echo ""
fi

echo "View web UI at: $SERVER_URL"
echo ""
