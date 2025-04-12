package hassclient

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"nhooyr.io/websocket"
)

// initialCmdId is the initial command ID for the websocket connection.
const initialCmdId = 2

// ErrInvalidResponse is an error that indicates the response received
// from the server is invalid or does not meet the expected format.
var ErrInvalidResponse = errors.New("invalid response")

// StateChange represents a change in the state of a Home Assistant entity.
// It contains the entity's ID, its previous state, and its new state.
type StateChange struct {
	EntityId string
	OldState string
	NewState string
}

type HassClient struct {
	state clientState

	url   string
	token string

	conn *websocket.Conn

	cmdId uint

	eventCmdId           uint
	eventSubscribers     []eventSubscriber
	eventSubscribersLock sync.Mutex

	readyCh  chan struct{}
	cmdIdCh  chan uint
	reconnCh chan struct{}
	closeCh  chan struct{}
}

// Connect initializes and returns a new instance of HassClient. It sets up the
// client with the provided URL and token, initializes internal state, and starts
// a background worker to handle client operations.
//
// Parameters:
//   - url: The URL of the Home Assistant server to connect to.
//   - token: The authentication token to use for connecting to the server.
//
// Returns:
//
//	*HassClient: A pointer to the initialized HassClient instance.
func Connect(url, token string) *HassClient {
	client := HassClient{
		state: stateInitial,

		url:   url,
		token: token,

		conn: nil,

		cmdId: initialCmdId,

		eventCmdId:           0,
		eventSubscribers:     []eventSubscriber{},
		eventSubscribersLock: sync.Mutex{},

		readyCh:  make(chan struct{}),
		cmdIdCh:  make(chan uint),
		reconnCh: make(chan struct{}),
		closeCh:  make(chan struct{}),
	}

	go client.startWorker()

	return &client
}

// SubscribeStateChanges subscribes to state change events for Home Assistant entities.
// It returns a channel that will receive StateChange events and a function that can
// be called to unsubscribe and close the channel.
//
// Returns:
//   - <-chan StateChange: A receive-only channel for state change events.
//   - func(): A function that can be called to unsubscribe and close the channel.
func (client *HassClient) SubscribeStateChanges() (<-chan StateChange, func()) {
	dataCh := make(chan StateChange)

	subscription := eventSubscriber{dataCh}

	client.eventSubscribersLock.Lock()
	client.eventSubscribers = append(client.eventSubscribers, subscription)
	client.eventSubscribersLock.Unlock()

	return dataCh, func() {
		client.eventSubscribersLock.Lock()

		if len(client.eventSubscribers) == 0 {
			client.eventSubscribersLock.Unlock()
			return
		}

		for i, other := range client.eventSubscribers {
			if other == subscription {
				client.eventSubscribers = append(
					client.eventSubscribers[:i],
					client.eventSubscribers[i+1:]...,
				)
				break
			}
		}

		client.eventSubscribersLock.Unlock()

		close(dataCh)
	}
}

// NotificationConfig holds configuration options for sending notifications.
// It controls how notifications are grouped and displayed on receiving devices.
type NotificationConfig struct {
	Tag     string // Unique identifier for the notification
	Group   string // Group identifier for grouping related notifications
	Channel string // Notification channel identifier
}

// SendNotification sends a notification to a Home Assistant mobile device.
//
// Parameters:
//   - deviceId: The ID of the mobile device to send the notification to
//   - title: The title of the notification
//   - message: The body content of the notification
//   - config: Configuration options for the notification
//
// Returns:
//   - error: An error if the notification could not be sent
func (client *HassClient) SendNotification(deviceId, title, message string, config NotificationConfig) error {
	eventCmdId, ok := <-client.cmdIdCh
	if !ok {
		return errors.New("client closed")
	}

	// Send subscription request
	err := client.sendJson(&callServiceNotifyRequest{
		callServiceRequest: callServiceRequest{
			envelope: envelope{
				ID:   eventCmdId,
				Type: "call_service",
			},
			Domain:  "notify",
			Service: "mobile_app_" + deviceId,
		},
		ServiceData: callServiceNotifyData{
			Title:   title,
			Message: message,
			Data: callServiceNotifyPlatformData{
				Tag:     config.Tag,
				Group:   config.Group,
				Channel: config.Channel,
				Push: callServiceNotifyPlatformPushData{
					InterruptionLevel: interruptionLevelActive,
				},
			},
		},
	})
	if err != nil {
		return err
	}

	return nil
}

// Close gracefully closes the connection to the Home Assistant server.
// It waits for the client to be ready before closing, and does nothing
// if the client is not ready.
func (client *HassClient) Close() {
	if !client.waitReady() {
		return
	}

	client.closeCh <- struct{}{}
}

// clientState represents the current state of the HassClient.
type clientState int

const (
	stateInitial    clientState = iota // Initial state before any connection attempt
	stateConnecting                    // In the process of connecting to Home Assistant
	stateReady                         // Connected and ready to send/receive messages
	stateClosed                        // Connection has been closed
)

// startWorker starts the main worker goroutine that manages the connection lifecycle.
// It handles connecting to the Home Assistant server, authentication, event subscription,
// and reconnecting if the connection is lost.
func (client *HassClient) startWorker() {
	for {
		if client.state == stateInitial || client.state == stateConnecting {
			log.Println("connecting to home assistant...")
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			conn, _, err := websocket.Dial(ctx, client.url, nil)
			cancel()
			if err != nil {
				log.Println("error: connect:", err)
				time.Sleep(1 * time.Second)
				continue
			}

			conn.SetReadLimit(512000000)

			client.conn = conn

			err = client.authenticate(client.token)
			if err != nil {
				log.Println("error: authenticate:", err)
				conn.Close(websocket.StatusNormalClosure, "")
				time.Sleep(1 * time.Second)
				continue
			}

			err = client.subscribeStateChanges()
			if err != nil {
				log.Println("error: subscribe state changes:", err)
				conn.Close(websocket.StatusNormalClosure, "")
				time.Sleep(1 * time.Second)
				continue
			}

			log.Println("connection successful")

			go client.startReadWorker()
			client.state = stateReady
		}

		if client.state == stateReady {
			select {
			case client.readyCh <- struct{}{}:
			case client.cmdIdCh <- client.nextCmdId():
			case <-client.reconnCh:
				log.Println("connection lost, trying to reconnect...")
				client.state = stateConnecting
			case <-client.closeCh:
				log.Println("closing connection...")
				client.state = stateClosed
			}
		}

		if client.state == stateClosed {
			client.conn.Close(websocket.StatusNormalClosure, "")
			client.eventSubscribersLock.Lock()
			for _, eventSub := range client.eventSubscribers {
				close(eventSub.dataCh)
			}
			close(client.readyCh)
			close(client.cmdIdCh)
			client.eventSubscribersLock.Unlock()
			break
		}
	}

	log.Println("connection closed")
}

// waitReady waits for the client to be in the ready state.
// It returns true if the client is ready, or false if the client is closed.
//
// Returns:
//   - bool: true if the client is ready, false if closed
func (client *HassClient) waitReady() bool {
	_, ok := <-client.readyCh
	return ok
}

// startReadWorker begins a goroutine that continuously reads messages from the
// Home Assistant WebSocket connection and processes them. It handles event messages
// and distributes them to all registered subscribers.
//
// This worker will notify the main worker to reconnect if the connection is lost.
func (client *HassClient) startReadWorker() {
	for {
		if !client.waitReady() {
			return
		}

		data, err := client.readData()
		if err != nil {
			log.Println("error: read websocket data:", err)
			break
		}

		var envelope envelope
		err = json.Unmarshal(data, &envelope)
		if err != nil {
			log.Println("error: parse json data:", err)
			continue
		}

		if envelope.ID == client.eventCmdId {
			if envelope.Type != "event" {
				log.Println("error: invalid message type:", envelope.Type)
				continue
			}

			var eventMessage eventMessage
			err = json.Unmarshal(data, &eventMessage)
			if err != nil {
				log.Println("error: failed to read event message:", err)
				continue
			}

			client.eventSubscribersLock.Lock()
			subscribers := append([]eventSubscriber{}, client.eventSubscribers...)
			client.eventSubscribersLock.Unlock()

			for _, subscriber := range subscribers {
				subscriber.dataCh <- StateChange{
					EntityId: eventMessage.Event.Data.EntityID,
					OldState: eventMessage.Event.Data.OldState.State,
					NewState: eventMessage.Event.Data.NewState.State,
				}
			}
		}
	}

	client.reconnCh <- struct{}{}
}

// eventSubscriber represents a subscriber to state change events.
// It contains a channel to receive StateChange events.
type eventSubscriber struct {
	dataCh chan StateChange
}

// nextCmdId returns the next available command ID and increments the internal counter.
//
// Returns:
//   - uint: The next available command ID
func (client *HassClient) nextCmdId() uint {
	cmdId := client.cmdId
	client.cmdId++
	return cmdId
}

// sendJson marshals the provided data to JSON and sends it over the WebSocket connection.
//
// Parameters:
//   - data: The data to marshal and send
//
// Returns:
//   - error: An error if marshaling or sending the data fails
func (client *HassClient) sendJson(data interface{}) error {
	bytes, err := json.Marshal(data)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	err = client.conn.Write(ctx, websocket.MessageText, bytes)
	if err != nil {
		return err
	}

	return nil
}

// readData reads a single message from the WebSocket connection and returns the raw bytes.
//
// Returns:
//   - []byte: The raw message data
//   - error: An error if reading from the connection fails or if the message type is not text
func (client *HassClient) readData() ([]byte, error) {
	msgType, bytes, err := client.conn.Read(context.Background())
	if err != nil {
		return nil, err
	}
	if msgType != websocket.MessageText {
		return nil, errors.New("received unexpected non-text message")
	}

	return bytes, nil
}

// readJson reads a single message from the WebSocket connection and unmarshals it into
// the provided data structure.
//
// Parameters:
//   - data: A pointer to the structure to unmarshal the JSON data into
//
// Returns:
//   - error: An error if reading from the connection fails, if the message type is not text,
//     or if unmarshaling fails
func (client *HassClient) readJson(data interface{}) error {
	msgType, bytes, err := client.conn.Read(context.Background())
	if err != nil {
		return err
	}
	if msgType != websocket.MessageText {
		return errors.New("received unexpected non-text message")
	}

	err = json.Unmarshal(bytes, data)
	if err != nil {
		return err
	}

	return nil
}

// authenticate performs the authentication handshake with the Home Assistant WebSocket API.
// It reads the initial auth_required message, sends the access token, and verifies
// that authentication was successful.
//
// Parameters:
//   - token: The Home Assistant long-lived access token
//
// Returns:
//   - error: An error if authentication fails or if unexpected messages are received
func (client *HassClient) authenticate(token string) error {
	// Read initial message; should be "auth_required"
	{
		var msgData envelope
		err := client.readJson(&msgData)
		if err != nil {
			return err
		}

		if msgData.Type != "auth_required" {
			return errors.New("received unexpected message type: " + msgData.Type)
		}
	}

	// Send auth message
	{
		msgData := authenticationRequest{
			Type:        "auth",
			AccessToken: token,
		}

		err := client.sendJson(&msgData)
		if err != nil {
			return err
		}
	}

	// Read auth response
	{
		var msgData envelope
		err := client.readJson(&msgData)
		if err != nil {
			return err
		}

		if msgData.Type != "auth_ok" {
			if msgData.Type == "auth_invalid" {
				return errors.New("invalid authentication token")
			}
			return errors.New("received unexpected message type: " + msgData.Type)
		}
	}

	return nil
}

// subscribeStateChanges subscribes to state change events from the Home Assistant WebSocket API.
// It sends a subscription request for the state_changed event type and verifies
// that the subscription was successful.
//
// Returns:
//   - error: An error if the subscription fails or if an invalid response is received
func (client *HassClient) subscribeStateChanges() error {
	eventCmdId := client.nextCmdId()

	// Send subscription request
	{
		err := client.sendJson(&subscribeEventsRequest{
			envelope:  envelope{ID: eventCmdId, Type: "subscribe_events"},
			EventType: "state_changed",
		})
		if err != nil {
			return err
		}
	}

	// Read success response
	{
		var returnData envelope
		err := client.readJson(&returnData)
		if err != nil {
			return err
		}

		if returnData.Success == nil || !*returnData.Success {
			return ErrInvalidResponse
		}
	}

	client.eventCmdId = eventCmdId

	return nil
}
