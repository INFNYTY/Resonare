.PHONY: test web-build web-dist-package admin-web-build sync-admin-web server-build leaf-build tui-build build-all sync-mygo-web mygo-build-linux mygo-build-linux-remote mygo-build-windows mygo-build-windows-remote mygo-build-android android-install-win mygo-doctor docs-dev docs-build release-packages

WIN_ADB ?= /mnt/c/Users/MRINF/AppData/Local/Android/Sdk/platform-tools/adb.exe

test:
	go test -v ./...

web-build:
	pnpm --dir apps/web build

web-dist-package: web-build
	mkdir -p build
	tar -czf build/resonare-web-dist.tar.gz -C apps/web/dist .

admin-web-build:
	pnpm --dir apps/admin-web build

docs-dev:
	pnpm --dir docs dev

docs-build:
	pnpm --dir docs build

sync-admin-web: admin-web-build
	rm -rf cmd/resonare-server/admindist/*
	cp -r apps/admin-web/dist/* cmd/resonare-server/admindist/

server-build: sync-admin-web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/resonare-server ./cmd/resonare-server

leaf-build: web-build
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/resonare-leaf ./cmd/resonare-leaf

tui-build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/resonare-tui ./cmd/resonare-tui

build-all: server-build leaf-build tui-build

release-packages: server-build leaf-build web-dist-package mygo-build-linux mygo-build-linux-remote mygo-build-windows mygo-build-windows-remote
	cd ecosystem/bot-adapter && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../../build/resonare-bot-adapter ./cmd/bot-adapter
	cd build && sha256sum resonare-* > SHA256SUMS.txt

sync-mygo-web: web-build
	rm -rf apps/mygo-app/webdist/*
	cp -r apps/web/dist/* apps/mygo-app/webdist/

mygo-build-linux: sync-mygo-web
	cd apps/mygo-app && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -I /lib64/ld-linux-x86-64.so.2" -o ../../build/resonare-desktop-linux .

mygo-build-linux-remote: sync-mygo-web
	cd apps/mygo-app && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -I /lib64/ld-linux-x86-64.so.2" -tags remote -o ../../build/resonare-remote-linux .

mygo-build-windows: sync-mygo-web
	cd apps/mygo-app && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o ../../build/resonare-desktop-windows.exe .

mygo-build-windows-remote: sync-mygo-web
	cd apps/mygo-app && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -tags remote -o ../../build/resonare-remote-windows.exe .

mygo-build-android: sync-mygo-web
	cd apps/mygo-app && go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17 build -platform android

android-install-win:
	"$(WIN_ADB)" install -r "$(shell wslpath -w "$(CURDIR)/apps/mygo-app/dist/android/resonare-1.0.0.apk")"

mygo-doctor:
	cd apps/mygo-app && go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17 doctor
