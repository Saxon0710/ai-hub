#!/bin/sh
set -e

version=$(cat ../VERSION 2>/dev/null || echo "")

while IFS= read -r theme; do
    echo "Building theme: $theme"
    rm -rf "build/$theme"
    cd "$theme"
    npm install
    DISABLE_ESLINT_PLUGIN='true' REACT_APP_VERSION=$version npm run build
    cd ..
done < THEMES
