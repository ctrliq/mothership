#!/bin/bash
set -e

# Substitute environment variables in repo files and copy to /etc/yum.repos.d/
for template in /opt/repos/*.repo.template; do
    repo_file="/etc/yum.repos.d/$(basename ${template%.template})"
    envsubst < "$template" > "$repo_file"
    echo "Created $repo_file from template"
done

# Execute the main command
exec "$@"
