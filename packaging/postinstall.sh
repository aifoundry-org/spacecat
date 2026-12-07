#!/bin/sh
set -e

[ -d /run/systemd/system ] || exit 0
systemctl daemon-reload || true
systemctl enable spacecat.service >/dev/null 2>&1 || true
systemctl restart spacecat.service || true
# First install: the service asks to be put on the tailnet; the link is in
# its log. See /usr/share/doc/spacecat/sharing.md.
