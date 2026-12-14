#!/bin/bash

go test -race -count=1 ./lib/... -timeout 30s -cover -v