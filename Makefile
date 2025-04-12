# Variables
GO_FILES := $(shell find . -type f -name '*.go')
BINARY_NAME := hass-location-notifier
DOCKER_IMAGE := hass-location-notifier

# Targets
$(BINARY_NAME): $(GO_FILES)
	go build -o $(BINARY_NAME)

.PHONY: docker
docker:
	docker build -t $(DOCKER_IMAGE) .

.PHONY: clean
clean:
	rm -f $(BINARY_NAME)
