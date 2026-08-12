package main

import "embed"

const embeddedResourcesRoot = "resources/embed"

//go:embed all:resources/embed
var embeddedResources embed.FS

//go:embed web/dist/*
var embeddedWebapp embed.FS
