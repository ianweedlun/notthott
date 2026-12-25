TAILWIND_BIN ?= /home/ian/notthott-data/third-party-pins/tailwindcss-4.3.5/tailwindcss-linux-x64

.PHONY: css templ generate test

css:
	$(TAILWIND_BIN) -i assets/app.css -o static/app.css --minify

templ:
	go tool templ generate

generate: templ css

test:
	go test ./...
