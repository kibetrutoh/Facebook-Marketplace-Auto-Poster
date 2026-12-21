.PHONY: run test tidy

run:
	@test -n "$(strip $(LISTINGS_PATH))" || { echo "LISTINGS_PATH is required" >&2; echo 'Usage: make run LISTINGS_PATH="/path/to/listings" MIN_DELAY=30s MAX_DELAY=60s' >&2; exit 2; }
	@test -n "$(strip $(MIN_DELAY))" || { echo "MIN_DELAY is required (for example 30s)" >&2; echo 'Usage: make run LISTINGS_PATH="/path/to/listings" MIN_DELAY=30s MAX_DELAY=60s' >&2; exit 2; }
	@test -n "$(strip $(MAX_DELAY))" || { echo "MAX_DELAY is required (for example 60s)" >&2; echo 'Usage: make run LISTINGS_PATH="/path/to/listings" MIN_DELAY=30s MAX_DELAY=60s' >&2; exit 2; }
	go run . -listings-path="$(LISTINGS_PATH)" -min-delay="$(MIN_DELAY)" -max-delay="$(MAX_DELAY)"

test:
	go test ./...

tidy:
	go mod tidy