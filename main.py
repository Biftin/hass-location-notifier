#!/usr/bin/env python3

import asyncio
import os
import signal

from home_assistant import HomeAssistantClient

VERSION = "0.1.0"

def get_env(name: str) -> str:
    value = os.environ.get(name)
    if not value:
        raise ValueError(f"Environment variable '{name}' is required.")
    return value

def get_config():
    return {
        "home_assistant_url": get_env("HOME_ASSISTANT_URL"),
        "home_assistant_token": get_env("HOME_ASSISTANT_TOKEN"),
    }

async def initialize_client(config):
    client = HomeAssistantClient(
        url=config["home_assistant_url"],
        token=config["home_assistant_token"],
        user_agent=f"HassLocationNotifier/{VERSION}"
    )

    connected_ok = await client.connect()
    if not connected_ok:
        print("Failed to connect to Home Assistant.")
        return
    print("Connected to Home Assistant successfully.")

    login_ok = await client.login()
    if not login_ok:
        print("Failed to log in to Home Assistant.")
        return
    print("Logged in to Home Assistant successfully.")

    subscribed_ok = await client.subscribe_events()
    if not subscribed_ok:
        print("Failed to subscribe to events.")
        return
    print("Subscribed to Home Assistant events successfully.")

    return client

async def handle_events(client: HomeAssistantClient):
    while True:
        event = await client.next_event()
        if event is None:
            break

        if not event.get("event_type") == "state_changed":
            continue

        event_data = event.get("data", {})

        if not event_data.get("entity_id", "").startswith("person."):
            continue

        person_id = event_data.get("entity_id").split(".")[1]
        new_location = event_data.get("new_state", {}).get("state", {})
        old_location = event_data.get("old_state", {}).get("state", {})

        if new_location == old_location:
            continue

        print(f"Person {person_id} moved from {old_location} to {new_location}")

async def main():
    config = get_config()
    client = await initialize_client(config)
    if client is None:
        return

    task = asyncio.create_task(handle_events(client))
    def shutdown():
        print("Shutting down...")
        task.cancel()
    loop = asyncio.get_running_loop()
    loop.add_signal_handler(signal.SIGINT, shutdown)
    loop.add_signal_handler(signal.SIGTERM, shutdown)

    try:
        await task
    except asyncio.CancelledError:
        print("Event handling task was cancelled.")
    finally:
        await client.disconnect()
        print("Disconnected from Home Assistant.")

if __name__ == "__main__":
    asyncio.run(main())
