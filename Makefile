.PHONY: dev dev-api dev-web build web test lint clean

# API on :8093, Vite on :5173 (proxies /api). The first start needs TAGEBUCH_ADMIN_PASSWORD.
dev:
	@$(MAKE) -j2 dev-api dev-web

dev-api:
	go run ./cmd/tagebuch

dev-web:
	cd web && npm run dev

web:
	cd web && npm ci --no-audit --no-fund && npm run build

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o tagebuch ./cmd/tagebuch

test:
	go vet ./...
	go test ./...
	cd web && npx tsc -b --noEmit && npx vitest run
	web/node_modules/.bin/biome lint

clean:
	rm -f tagebuch
	find web/dist -mindepth 1 ! -name .gitkeep -delete
