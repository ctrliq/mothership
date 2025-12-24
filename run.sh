#!/usr/bin/env bash
# Helper script to build and run the Mothership main container with depot credentials

set -e

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Default .env file location
ENV_FILE="${1:-.scratch/.env}"

# If the env file path is relative, make it absolute from PROJECT_ROOT
if [[ "$ENV_FILE" != /* ]]; then
    ENV_FILE="$PROJECT_ROOT/$ENV_FILE"
fi

# Show usage
usage() {
    cat <<EOF
Usage: $0 [ENV_FILE] [-- ADDITIONAL_ARGS]

Build and run the Mothership main container with depot credentials.

Arguments:
  ENV_FILE          Path to .env file with CIQ_DEPOT_USER and CIQ_DEPOT_PASSWORD
                    Default: .scratch/.env

Examples:
  $0                                    # Use default .scratch/.env
  $0 /path/to/my.env                    # Use custom .env file
  $0 .scratch/.env -- --help            # Pass --help to the container

EOF
    exit 1
}

# Check for help flag
if [[ "$1" == "-h" || "$1" == "--help" ]]; then
    usage
fi

# Check if .env file exists
if [[ ! -f "$ENV_FILE" ]]; then
    echo "Error: .env file not found at $ENV_FILE"
    echo "Please create it with CIQ_DEPOT_USER and CIQ_DEPOT_PASSWORD"
    echo ""
    echo "Run '$0 --help' for usage information"
    exit 1
fi

echo "Using .env file: $ENV_FILE"

# Build the Docker image
echo "Building Docker image..."
docker build -t mothership-main:latest -f "$PROJECT_ROOT/DOCKERFILE" "$PROJECT_ROOT"

# Shift past the env file argument if provided
if [[ -n "$1" && "$1" != "--" ]]; then
    shift
fi

# Skip the -- separator if present
if [[ "$1" == "--" ]]; then
    shift
fi

# Run the container with environment variables from .env
echo "Running container with depot credentials..."
docker run --rm \
    --env-file "$ENV_FILE" \
    -v /opt/srcs:/opt/srcs \
    mothership-main:latest "$@"
