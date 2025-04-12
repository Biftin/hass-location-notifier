# Home Assistant Location Notifier

## Overview

This project integrates with Home Assistant to provide notifications about location changes of people. It monitors state changes of entities in Home Assistant and sends customized notifications to specified devices when a person arrives at or leaves a location.

## Features

- Monitors state changes of Home Assistant entities.
- Sends notifications to devices using Home Assistant's notification services.
- Supports customizable message templates for arrivals and departures.

## Configuration

The application requires a `config.yaml` file with the following structure:

```yaml
hass:
  server: "<Home Assistant server URL>"
  token: "<Long-lived access token>"

people:
  - id: "<person_id>"
    name: "<Person Name>"
    notification_device: "<Device ID>"

locations:
  - id: "<location_id>"
    name: "<Location Name>"
    texts:
      arrive: "<Arrival message>"
      leave: "<Departure message>"

templates:
  arrive:
    you: "<Template for your arrival>"
    other: "<Template for others' arrival>"
  leave:
    you: "<Template for your departure>"
    other: "<Template for others' departure>"
```

## Usage

1. Build the project using the provided `Makefile`:
   ```bash
   make
   ```

2. Run the application:
   ```bash
   ./hass-location-notifier
   ```

3. Optionally, use Docker to build and run the application:
   ```bash
   make docker
   ```

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.
