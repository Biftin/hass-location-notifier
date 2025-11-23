# Home Assistant Location Notifier

A Python-based service that connects to Home Assistant via WebSocket to listen for location-based events (and potentially other state changes).

## Features

- Connects to Home Assistant WebSocket API.
- Authenticates using Long-Lived Access Tokens.
- Subscribes to `state_changed` events.
- Designed to run as a Home Assistant Add-on or a standalone container/script.

## Configuration

The application requires the following configuration, which can be provided via environment variables:

| Variable | Description | Example |
|----------|-------------|---------|
| `HOME_ASSISTANT_URL` | The WebSocket URL for your Home Assistant instance. | `ws://homeassistant.local:8123/api/websocket` |
| `HOME_ASSISTANT_TOKEN` | A Long-Lived Access Token created in your Home Assistant profile. | `eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...` |

## Running Locally

1.  **Clone the repository:**
    ```bash
    git clone https://github.com/Biftin/hass-location-notifier.git
    cd hass-location-notifier
    ```

2.  **Install dependencies:**

    This project uses `pyproject.toml` for dependency management. You can install the dependencies using pip:

    ```bash
    pip install .
    ```

    Or manually install the required package:
    ```bash
    pip install websockets
    ```

3.  **Set environment variables:**
    ```bash
    export HOME_ASSISTANT_URL="ws://<your-ha-ip>:8123/api/websocket"
    export HOME_ASSISTANT_TOKEN="<your-long-lived-access-token>"
    ```

4.  **Run the script:**
    ```bash
    python main.py
    ```