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

echo "Building Docker image..."
docker build -t mothership-refactor -f DOCKERFILE .

echo ""
echo "Starting interactive shell in container with credentials from $ENV_FILE..."
echo "Repos will be configured with depot credentials"
echo "Type 'exit' to leave the container"
echo ""

# The entrypoint script will substitute env vars into repo files, then exec bash
docker run --rm -it --env-file "$ENV_FILE" mothership-refactor bash
