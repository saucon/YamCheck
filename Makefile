APP := dist/YamCheck.app
BIN := $(APP)/Contents/MacOS/yamcheck
DMG := dist/YamCheck.dmg

.PHONY: app dmg run test check generate verify clean

# Build the sandboxed, signed app bundle.
app:
	rm -rf "$(APP)" dist/icon.iconset
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	go build -trimpath -ldflags "-s -w" -o "$(BIN)" ./cmd/yamcheck
	go run ./cmd/icon dist/icon.iconset
	iconutil -c icns -o "$(APP)/Contents/Resources/icon.icns" dist/icon.iconset
	cp packaging/Info.plist "$(APP)/Contents/Info.plist"
	codesign --force --options runtime --entitlements packaging/sandbox.entitlements --sign - "$(APP)"
	$(MAKE) verify

# Show that the signature is intact and the sandbox is the only entitlement.
verify:
	codesign --verify --strict --verbose=2 "$(APP)"
	codesign -d --entitlements - "$(APP)"

# Build a disk image with a fresh app and a shortcut to Applications.
dmg:
	rm -rf dist/dmg "$(DMG)"
	mkdir -p dist/dmg
	$(MAKE) app APP="dist/dmg/YamCheck.app"
	ln -s /Applications dist/dmg/Applications
	hdiutil create -volname "YamCheck" -srcfolder dist/dmg -format UDZO "$(DMG)"
	hdiutil verify "$(DMG)"
	rm -rf dist/dmg

run: app
	open "$(APP)"

test:
	go test -race -cover ./...

check:
	gofumpt -l -w cmd internal
	go vet ./...
	staticcheck ./...
	gosec -quiet ./cmd/... ./internal/...

generate:
	wire ./cmd/yamcheck

clean:
	rm -rf dist
