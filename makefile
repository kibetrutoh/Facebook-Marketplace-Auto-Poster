LISTINGS_PATH ?= /mnt/c/Users/KWANDAPCHUMBA/Documents/Mophones

.PHONY: run test tidy

run:
	go run . -listings-path="$(LISTINGS_PATH)"

test:
	go test ./...

tidy:
	go mod tidy