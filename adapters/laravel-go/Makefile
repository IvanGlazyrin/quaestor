# local packaging (no registry)

ADAPTER := $(CURDIR)
UI_SRC  := $(CURDIR)/../../packages/ui

.PHONY: build-ui embed test install admin-install

# build the React bundle and embed it
build-ui:
	cd $(UI_SRC) && npm run build

embed: build-ui
	# Canonical sync: copies only the served subset (no lib/, no sourcemaps) and writes the source manifest.
	node $(CURDIR)/../../scripts/sync-ui-assets.mjs

test:
	go test ./...

# `admin:install` equivalent (local scaffold)
admin-install install: embed
	go run ./cmd/admin-install -resource-dir admin/resources -ui-dist ui/dist -ui-source $(UI_SRC)/dist
