package main

import "embed"

//go:embed resources/*
var embeddedResources embed.FS

//go:embed webapp/*
var embeddedWebapp embed.FS
