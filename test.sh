#!/bin/bash

go test -race -count=1 ./cmd/... ./lib/... -timeout 30s -cover -v