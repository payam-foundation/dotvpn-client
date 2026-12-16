# Common local jobs. CI remains the source of truth for release packaging.
.PHONY: test vet netcheck-test ipc-test mobile-vet clean

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

# Packages touched by Network test (netcheck) + sealed report upload.
netcheck-test:
	go test -race -count=1 ./internal/netcheck/ ./internal/report/ ./internal/reportqueue/ ./mobile/

ipc-test:
	go test -race -count=1 ./internal/ipc/

mobile-vet:
	GOOS=android GOARCH=arm64 go vet ./...
	go test -race -count=1 ./mobile/

clean:
	rm -rf desktop/Dot\ VPN.app desktop/build/bin desktop/dotvpn-desktop
