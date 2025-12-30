#!/usr/bin/env bash
set -e

# Default env file path
ENV_FILE="${1:-.scratch/.env}"

if [ ! -f "$ENV_FILE" ]; then
    echo "Error: Environment file not found: $ENV_FILE"
    echo "Usage: $0 [env-file]"
    echo "Example: $0 .scratch/.env"
    exit 1
fi

# Get the absolute path to the project root
PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "Building Docker image..."
docker build -t mothership-refactor -f DOCKERFILE .

echo ""
echo "Starting interactive shell in container with credentials from $ENV_FILE..."
echo "Source code is mounted at /app for live development"
echo "Run 'go build -o /tmp/mship ./cmd/main && /tmp/mship' to test your changes"
echo "Type 'exit' to leave the container"
echo ""

# Mount source code into the container for live development
docker run --rm -it \
  --env-file "$ENV_FILE" \
  -v "$PROJECT_ROOT:/app" \
  -w /app \
  mothership-refactor bash
