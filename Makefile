.PHONY: test vet build integration clean

test:
	go test ./...

vet:
	go vet ./...

build:
	go build -o taildesk ./cmd/taildesk

integration:
	bash scripts/integration.sh

clean:
	rm -f taildesk taildesk-integration-bin