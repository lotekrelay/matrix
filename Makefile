.PHONY: test vet lint fuzz build guide check tidy

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

build:
	go build ./...

FUZZTIME ?= 5s

fuzz:
	@for target in $$(grep -ho '^func Fuzz[A-Za-z0-9_]*' *_test.go 2>/dev/null | cut -d' ' -f2); do \
		echo "fuzzing $$target for $(FUZZTIME)"; \
		go test -run '^$$' -fuzz "^$$target\$$" -fuzztime $(FUZZTIME) . || exit 1; \
	done

check: vet lint test build

guide: # "make guide" or "make guide PAGE=button"
	go run ./cmd/guide $(PAGE) 

tidy:
	go mod tidy
