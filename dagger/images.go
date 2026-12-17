package main

const (
	// renovate: datasource=docker depName=ghcr.io/jwhumphries/app-base-dev
	devImage = "ghcr.io/jwhumphries/app-base-dev:latest@sha256:918e67f13995bac48e443d04d01a3b7a8d9260dcd5cf16101fa670a624f1568f"
	// renovate: datasource=docker depName=golangci/golangci-lint
	lintImage = "golangci/golangci-lint:v2.16.0-alpine@sha256:6f57a3cf4ec1cfcfc6d7f17eaf42b139372d760baa4b4ef11323d72d0be28ad5"
	// renovate: datasource=docker depName=alpine
	alpineImage = "alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc"
	// renovate: datasource=docker depName=ghcr.io/gohugoio/hugo
	hugoImage = "ghcr.io/gohugoio/hugo:v0.172.3@sha256:9a16babd604d23ada7858b9171a4d7d9c5c74c468c71548ba84ef6f4a8b7c050"
	// renovate: datasource=docker depName=alpine/helm
	helmImage = "alpine/helm:4.3.3@sha256:7a67b35df96f2ebc295072d4748a82853224c8ea70eed5aaddc107482d0589ba"
)
