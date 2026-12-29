.PHONY: test vet lint fuzz examples guide check tidy

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...
	cd examples && golangci-lint run --config ../.golangci.yml ./...

FUZZTIME ?= 5s

fuzz:
	@for target in $$(grep -ho '^func Fuzz[A-Za-z0-9_]*' *_test.go 2>/dev/null | cut -d' ' -f2); do \
		echo "fuzzing $$target for $(FUZZTIME)"; \
		go test -run '^$$' -fuzz "^$$target\$$" -fuzztime $(FUZZTIME) . || exit 1; \
	done

check: vet lint test examples

examples:
	cd examples && go vet ./... && go test -race -count=1 ./... && go build ./...

# guide runs the interactive guide: "make guide", or "make guide PAGE=button" to open it at a page.
guide:
	cd examples && go run ./guide $(PAGE)

tidy:
	go mod tidy
	cd examples && go mod tidy
