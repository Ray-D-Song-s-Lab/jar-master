package main

import "embed"

//go:embed resources/*
var embeddedResources embed.FS

//go:embed web/dist/*
var embeddedWebapp embed.FS
