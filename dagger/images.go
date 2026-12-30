package main

const (
	// renovate: datasource=docker depName=ghcr.io/jwhumphries/app-base-dev
	devImage = "ghcr.io/jwhumphries/app-base-dev:latest@sha256:1dad18b491c9dc9fdc39a33345bef6d7dcfbf0b16a2fbf1f46c9934796a3d5a4"
	// renovate: datasource=docker depName=golangci/golangci-lint
	lintImage = "golangci/golangci-lint:v2.16.0-alpine@sha256:6f57a3cf4ec1cfcfc6d7f17eaf42b139372d760baa4b4ef11323d72d0be28ad5"
	// renovate: datasource=docker depName=alpine
	alpineImage = "alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e"
	// renovate: datasource=docker depName=ghcr.io/gohugoio/hugo
	hugoImage = "ghcr.io/gohugoio/hugo:v0.173.2@sha256:0529a63bdeefc210bf91fda7beb9db9a9a98bb385e3453b3e3936b6b33a992e1"
	// renovate: datasource=docker depName=alpine/helm
	helmImage = "alpine/helm:4.3.3@sha256:7a67b35df96f2ebc295072d4748a82853224c8ea70eed5aaddc107482d0589ba"
	// renovate: datasource=docker depName=litestream/litestream
	litestreamImage = "litestream/litestream:0.5.21@sha256:6b1f965e3f8d6bc6b8b6664f956526b340e10b5f7ae04dc2b51c9cbce097d1a1"
)
