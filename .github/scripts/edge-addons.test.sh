#!/usr/bin/env bash
# Runs edge-addons.sh against a stand-in for curl that answers as the Edge
# Add-ons API does.
#
# Run by hand and by CI: `bash .github/scripts/edge-addons.test.sh`
set -uo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"

cat > "$work/bin/curl" <<'EOF'
#!/usr/bin/env bash
# Answers the upload and the submission the way the API does: 202 with an
# operation to follow, then the operation's state. SUBMIT_ANSWER is what the
# submission's operation ends as.
out="" method=GET url=""
while [ $# -gt 0 ]; do
  case $1 in
    -o) out=$2; shift ;;
    -X) method=$2; shift ;;
    -H|-T|-d|-D) shift ;;
    http*) url=$1 ;;
  esac
  shift
done
echo "$method $url" >> "$CALLS"
case "$method $url" in
  "POST "*/submissions/draft/package) printf 'HTTP/1.1 202\r\nLocation: /operations/up\r\n\r\n'; : > "$out" ;;
  "POST "*/submissions) printf 'HTTP/1.1 202\r\nLocation: /operations/sub\r\n\r\n'; : > "$out" ;;
  *"/draft/package/operations/up") echo '{"status":"Succeeded"}' ;;
  *"/submissions/operations/sub") echo "$SUBMIT_ANSWER" ;;
  *) echo "unexpected call $method $url" >&2; exit 22 ;;
esac
EOF
chmod +x "$work/bin/curl"

export PATH="$work/bin:$PATH" CALLS="$work/calls"
export EDGE_PRODUCT_ID=product EDGE_CLIENT_ID=client EDGE_API_KEY=key
: > "$work/ext.zip"

failed=0
check() {
  local what=$1 want_exit=$2 want_calls=$3 answer=$4
  shift 4
  : > "$CALLS"
  SUBMIT_ANSWER=$answer bash "$here/edge-addons.sh" "$@" > "$work/said" 2>&1
  local got=$?
  local calls
  calls=$(awk '{ sub(/.*\/products\/product/, "", $2); print $1, $2 }' "$CALLS" | paste -sd' ' -)
  if [ "$got" != "$want_exit" ] || [ "$calls" != "$want_calls" ]; then
    echo "$what: exit $got, calls '$calls', want exit $want_exit, calls '$want_calls'"
    sed 's/^/  /' "$work/said"
    failed=1
  fi
}

upload_and_submit='POST /submissions/draft/package GET /submissions/draft/package/operations/up POST /submissions GET /submissions/operations/sub'
submit='POST /submissions GET /submissions/operations/sub'
in_review='{"status":"Failed","errorCode":"InProgressSubmission","message":"Can'"'"'t publish extension as your extension submission is in progress."}'
nothing='{"status":"Failed","errorCode":"NoModulesUpdated","message":"No modules were updated."}'
refused='{"status":"Failed","errorCode":"SubmissionValidationError","message":"The package is invalid."}'

check 'a release that goes through' 0 "$upload_and_submit" '{"status":"Succeeded"}' "$work/ext.zip" notes
check 'a release while the one before is in review' 0 "$upload_and_submit" "$in_review" "$work/ext.zip" notes
check 'a release Edge refuses' 1 "$upload_and_submit" "$refused" "$work/ext.zip" notes
check 'the waiting draft once the review is over' 0 "$submit" '{"status":"Succeeded"}' --draft notes
check 'the waiting draft while the review goes on' 0 "$submit" "$in_review" --draft notes
check 'no draft waiting' 0 "$submit" "$nothing" --draft notes
check 'a draft Edge refuses' 1 "$submit" "$refused" --draft notes

if [ "$failed" = 0 ]; then
  echo "edge-addons: every check holds"
fi
exit "$failed"
