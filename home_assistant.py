import json
from websockets.asyncio.client import connect

class HomeAssistantClient:
    def __init__(self, url: str, token: str, user_agent: str = ""):
        self.url = url
        self.token = token
        self.user_agent = user_agent
        self.connection = None
        self.logged_in = False
        self.subscribed = False

    async def connect(self) -> bool:
        headers = {"Authorization": f"Bearer {self.token}"}

        try:
            self.connection = await connect(
                self.url,
                additional_headers=headers,
                user_agent_header=self.user_agent
            )
            return True
        except Exception as e:
            print(f"Error connecting to Home Assistant: {e}")
            return False

    async def login(self) -> bool:
        if not self.connection:
            return False

        # Wait for auth_required message
        try:
            message = await self.connection.recv()
            message_data = json.loads(message)
            if message_data.get("type") != "auth_required":
                print(f"Unexpected message during login: {message_data}")
                return False
        except Exception as e:
            print(f"Error receiving data: {e}")
            return False

        # Build login payload
        payload = {
            "type": "auth",
            "access_token": self.token
        }
        json_payload = json.dumps(payload)

        # Send authentication message and check response
        try:
            await self.connection.send(json_payload)
            response = await self.connection.recv()
            response_data = json.loads(response)
            if response_data.get("type") == "auth_ok":
                self.logged_in = True
                return True
            else:
                print(f"Authentication failed: {response_data}")
                return False
        except Exception as e:
            print(f"Error during authentication: {e}")
            return False

    async def subscribe_events(self) -> bool:
        if self.subscribed:
            return True

        if not self.connection or not self.logged_in:
            return False

        subscribe_payload = {
            "id": 1,
            "type": "subscribe_events",
            "event_type": "state_changed"
        }
        try:
            await self.connection.send(json.dumps(subscribe_payload))
            response = await self.connection.recv()
            response_data = json.loads(response)
            if response_data.get("success"):
                self.subscribed = True
                return True
            else:
                print(f"Subscription failed: {response_data}")
                return False
        except Exception as e:
            print(f"Error subscribing to events: {e}")
            return False

    async def next_event(self) -> dict | None:
        if not self.connection or not self.logged_in or not self.subscribed:
            return None

        while True:
            try:
                message = await self.connection.recv()
                message_data = json.loads(message)
                if message_data.get("type") == "event":
                    return message_data.get("event", {})
                continue
            except Exception as e:
                print(f"Error receiving event: {e}")
                return None

    async def disconnect(self) -> None:
        if self.connection:
            await self.connection.close()
