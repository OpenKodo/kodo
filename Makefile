VERSION ?= 0.5.1
LDFLAGS := -s -w -X github.com/OpenKodo/kodo/internal/update.Version=$(VERSION)

.PHONY: all build test bench vet package-mac package-win package-linux clean

all: vet test package-mac

build:
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -o ./bin/kodo ./cmd/kodo

vet:
	CGO_ENABLED=0 go vet ./...

test:
	CGO_ENABLED=0 go test -v -count=1 ./...

bench:
	CGO_ENABLED=0 go test -bench=. -benchmem -run=^$$ ./internal/ui

package-mac:
	chmod +x ./scripts/package-macos.sh
	VERSION=$(VERSION) ./scripts/package-macos.sh

package-win:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="$(LDFLAGS) -H=windowsgui" -o ./dist/kodo-windows-amd64.exe ./cmd/kodo

package-linux:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o ./dist/kodo-linux-amd64 ./cmd/kodo

clean:
	rm -rf bin dist
