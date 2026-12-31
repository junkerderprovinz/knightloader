#!/usr/bin/env bash
# Waits for the signature of a release's checksums.txt and puts it beside the
# list, once it holds for every file in the folder.
#
#   await-signature.sh <dir>
#
# The key is on the maintainer's machine alone, which signs the list this run
# uploaded as update-checksums and hands the signature back as the commit status
# update-signature. Anyone who may write to the repository can set a status, so
# each one is checked with the keys the released app has built in. A run
# that waited in vain is started again with "Re-run failed jobs".
set -euo pipefail

dir=$1
verify=${RUNNER_TEMP:-/tmp}/verify
go build -o "$verify" ./internal/update/verify

echo "waiting for the signature of $GITHUB_REF_NAME"
for ((i = 0; i < 480; i++)); do
  if gh api --paginate "repos/$GITHUB_REPOSITORY/commits/$GITHUB_SHA/statuses" \
    -q '.[] | select(.context == "update-signature") | .description' > "$dir/checksums.txt.sig" &&
    [ -s "$dir/checksums.txt.sig" ] && "$verify" "$GITHUB_REF_NAME" "$dir"; then
    exit 0
  fi
  sleep 15
done
echo "::error::nobody signed the checksums of $GITHUB_REF_NAME within two hours" >&2
exit 1
