SHELL := /bin/sh

.PHONY: build backend frontend test run docker clean

frontend:
	cd frontend && npm ci && npm run build

backend:
	go build -o videovault .

build: frontend backend

test:
	go test ./...

run:
	go run .

docker:
	docker build -f deploy/Dockerfile -t company-video:1.0.14 .

clean:
	rm -f videovault
