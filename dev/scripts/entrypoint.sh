#!/usr/bin/env sh
set -e  # Exit on error

cd /app

echo "Starting in development mode..."

echo "Generating templates and downloading vendor assets..."
make templ-generate
npm run vendor

echo "Starting dev server..."
air &

echo "Starting templ watch..."
make templ-watch &

echo "Starting tailwind watch..."
npx @tailwindcss/cli -i ./static/css/input.css -o ./static/css/style.css --watch

wait
