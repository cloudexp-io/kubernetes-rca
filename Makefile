.PHONY: fmt lint test

fmt:
	go fmt ./...

lint:
	@echo "lint: not configured yet"

test:
	go test ./...

