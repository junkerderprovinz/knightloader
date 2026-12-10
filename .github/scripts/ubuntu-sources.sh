#!/usr/bin/env bash
# Adds the Ubuntu archive to apt when the runner image lists none, as some
# ubuntu-latest images do, so GTK and WebKit can still be installed.
set -euo pipefail

if grep -rqsE 'ubuntu\.com/ubuntu' /etc/apt/sources.list /etc/apt/sources.list.d; then
  exit 0
fi

. /etc/os-release
case "$(dpkg --print-architecture)" in
  amd64 | i386)
    archive=http://archive.ubuntu.com/ubuntu
    security=http://security.ubuntu.com/ubuntu
    ;;
  *)
    archive=http://ports.ubuntu.com/ubuntu-ports
    security=$archive
    ;;
esac

sudo tee /etc/apt/sources.list.d/ubuntu.sources >/dev/null <<EOF
Types: deb
URIs: $archive
Suites: $VERSION_CODENAME $VERSION_CODENAME-updates
Components: main universe
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg

Types: deb
URIs: $security
Suites: $VERSION_CODENAME-security
Components: main universe
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg
EOF
echo "apt had no Ubuntu sources, added $archive for $VERSION_CODENAME"
