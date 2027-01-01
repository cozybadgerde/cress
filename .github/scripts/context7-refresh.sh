#!/usr/bin/env bash
set -euo pipefail

if [[ ${RELEASE_TAG%%+*} == *-* ]]; then
  echo "Skipping the Context7 refresh for prerelease $RELEASE_TAG."
  exit 0
fi

if [[ -z ${CONTEXT7_API_KEY:-} ]]; then
  echo "CONTEXT7_API_KEY is not set. $RELEASE_TAG is published; only the Context7 refresh is missing." >&2
  exit 1
fi

if ! curl --fail-with-body --silent --show-error --max-time 60 \
  --request POST https://context7.com/api/v1/refresh \
  --header "Authorization: Bearer $CONTEXT7_API_KEY" \
  --header "Content-Type: application/json" \
  --data '{"libraryName":"/cozybadgerde/cress"}'; then
  echo >&2
  echo "Context7 refresh failed. $RELEASE_TAG is published; only the refresh needs a retry." >&2
  exit 1
fi
printf '\nContext7 refresh started. Check the library logs for the indexing result.\n'
