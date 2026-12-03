# local packaging (no registry)

ADAPTER := $(CURDIR)
UI_SRC  := $(CURDIR)/../../packages/ui

.PHONY: build-ui embed test install admin-install

# build the React bundle and embed it
build-ui:
	cd $(UI_SRC) && npm run build

embed: build-ui
	mkdir -p ui/dist
	cp -r $(UI_SRC)/dist/* ui/dist/

test:
	go test ./...

# `admin:install` equivalent (local scaffold)
admin-install install: embed
	go run ./cmd/admin-install -resource-dir admin/resources -ui-dist ui/dist -ui-source $(UI_SRC)/dist
