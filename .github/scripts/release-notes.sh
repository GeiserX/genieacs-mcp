#!/usr/bin/env bash
# The GitHub Release notes for a tag, from its CHANGELOG.md entry. release.yml runs it on every
# v* tag before anything is published, and it serves for a tag by hand:
# `.github/scripts/release-notes.sh v0.5.0`. Relative links become links into the tagged tree,
# so they work on the Releases page. A major release (X.0.0) needs its section in UPGRADING.md,
# "## Upgrading to X.0", and the notes link it: a major without that section fails here.
set -euo pipefail
tag="${1:?usage: release-notes.sh vX.Y.Z}"
version="${tag#v}"
repo="${GITHUB_REPOSITORY:-GeiserX/genieacs-mcp}"
ref="${RELEASE_NOTES_REF:-$tag}"
cd "$(dirname "$0")/../.."

notes=$(awk -v h="## $version " 'index($0, h) == 1 { f = 1; next } f && /^## / { exit } f' CHANGELOG.md | sed '/./,$!d')
if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
  echo "release-notes: CHANGELOG.md has no '## $version ' entry" >&2
  exit 1
fi

case "$version" in
  *.0.0)
    major="${version%%.*}"
    if ! grep -Fqx "## Upgrading to $major.0" UPGRADING.md 2>/dev/null; then
      echo "release-notes: $version is a major release and UPGRADING.md has no '## Upgrading to $major.0' section" >&2
      exit 1
    fi
    notes="Upgrading? Read [Upgrading to $major.0](UPGRADING.md#upgrading-to-${major}0): what changed and every step.

$notes"
    ;;
esac

printf '%s\n' "$notes" | REF="$ref" REPO="$repo" perl -pe \
  's{\]\((?!https?://|#|mailto:)([^)\s]+)\)}{](https://github.com/$ENV{REPO}/blob/$ENV{REF}/$1)}g'
