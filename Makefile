.PHONY: test web-build admin-web-build sync-admin-web server-build leaf-build build-all sync-mygo-web mygo-build-linux mygo-build-windows mygo-doctor

test:
	go test -v ./...

web-build:
	pnpm --dir apps/web build

admin-web-build:
	pnpm --dir apps/admin-web build

sync-admin-web: admin-web-build
	rm -rf cmd/resonare-server/admindist/*
	cp -r apps/admin-web/dist/* cmd/resonare-server/admindist/

server-build: sync-admin-web
	go build -o build/resonare-server ./cmd/resonare-server

leaf-build: web-build
	go build -o build/resonare-leaf ./cmd/resonare-leaf

build-all: server-build leaf-build

sync-mygo-web: web-build
	rm -rf apps/mygo-app/webdist/*
	cp -r apps/web/dist/* apps/mygo-app/webdist/

mygo-build-linux: sync-mygo-web
	cd apps/mygo-app && CGO_ENABLED=0 go build -o ../../build/resonare-poc-linux .

mygo-build-windows: sync-mygo-web
	cd apps/mygo-app && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o ../../build/resonare-poc-windows.exe .

mygo-doctor:
	cd apps/mygo-app && go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17 doctor
