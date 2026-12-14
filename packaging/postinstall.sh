#!/bin/sh
set -e

[ -d /run/systemd/system ] || exit 0
systemctl daemon-reload || true
systemctl enable spacecat.service >/dev/null 2>&1 || true
systemctl restart spacecat.service || true
# First install: the service asks to be put on the tailnet; the link is in
# its log. See /usr/share/doc/spacecat/sharing.md.
cat <<'MSG'
spacecat is running. Next:
  journalctl -u spacecat -f    # once: open the link it prints to put it on your tailnet
Then each user of this machine, as that user:
  spacecat setup               # so @shelley comments reach their Shelley
  sudo loginctl enable-linger $USER   # on a server or VM: keeps it running after logout
  spacecat link                # ties their browser to their account
MSG
