#!/bin/bash
set -e

CONFIG_PATH=/data/options.json

# Parse config if it exists
if [ -f "$CONFIG_PATH" ]; then
    HA_URL=$(jq --raw-output '.home_assistant_url // empty' $CONFIG_PATH)
    HA_TOKEN=$(jq --raw-output '.home_assistant_token // empty' $CONFIG_PATH)
fi

# Set environment variables
if [ -n "$HA_URL" ]; then
    export HOME_ASSISTANT_URL="$HA_URL"
fi

if [ -n "$HA_TOKEN" ]; then
    export HOME_ASSISTANT_TOKEN="$HA_TOKEN"
fi

# Fallback to Supervisor Token if not set
if [ -z "$HOME_ASSISTANT_TOKEN" ]; then
    echo "Using SUPERVISOR_TOKEN"
    export HOME_ASSISTANT_TOKEN="$SUPERVISOR_TOKEN"
fi

# Fallback URL
if [ -z "$HOME_ASSISTANT_URL" ]; then
    echo "Using default Supervisor WebSocket URL"
    export HOME_ASSISTANT_URL="ws://supervisor/core/websocket"
fi

echo "Starting Home Assistant Location Notifier..."
exec python3 /app/main.py
