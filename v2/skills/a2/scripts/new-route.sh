#!/bin/bash
# Creates a new route and regenerates routing files.
# Usage: new-route.sh <NAME> <DESCRIPTION> [--secure]
# Looks for api/routes in the current directory or any parent.

if [ -z "$1" ] || [ -z "$2" ]; then
    echo "Usage: new-route.sh <NAME> <DESCRIPTION> [--secure]"
    echo "Example: new-route.sh GetUser 'Get user by id'"
    exit 1
fi

NAME="$1"
DESCRIPTION="$2"
SECURE="$3"

# Find the project root (closest directory containing api/routes)
PROJECT_ROOT="$(pwd)"
while [ "$PROJECT_ROOT" != "/" ]; do
    if [ -d "$PROJECT_ROOT/api/routes" ]; then
        break
    fi
    PROJECT_ROOT="$(dirname "$PROJECT_ROOT")"
done

if [ ! -d "$PROJECT_ROOT/api/routes" ]; then
    echo "Error: api/routes not found in $(pwd) or any parent"
    exit 1
fi

cd "$PROJECT_ROOT/api/routes" || exit 1

# Pick the latest version folder (v*)
LATEST_VERSION=$(ls -d v* 2>/dev/null | sort -V | tail -1)
if [ -z "$LATEST_VERSION" ]; then
    echo "Error: no version folder (v*) found in api/routes"
    exit 1
fi

cd "$LATEST_VERSION" || exit 1

# Create the package folder if missing (folder name = package name)
if [ ! -d "$NAME" ]; then
    mkdir -p "$NAME"
    echo "Created package: $NAME"
fi

cd "$NAME" || exit 1

# Create the route
if [ "$SECURE" = "--secure" ]; then
    a2 add-route "$NAME" "$DESCRIPTION" --sequre
else
    a2 add-route "$NAME" "$DESCRIPTION"
fi

# Regenerate routing files
cd "$PROJECT_ROOT" || exit 1
a2 generate

echo "✓ Route $NAME created and generated"
