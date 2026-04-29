.PHONY: build run clean tidy

build: tidy
	go build -o jiradump .

tidy:
	go mod tidy

clean:
	rm -f jiradump
	rm -rf output/
