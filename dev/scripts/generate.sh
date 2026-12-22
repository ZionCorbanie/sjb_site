#!/bin/sh
set -e

cd /app

if [ "$ENVIRONMENT" = "development" ]; then
    make tailwind-watch
    make templ-watch
else
    make vendor-assets
    make tailwind-build
    make templ-generate
fi
