#!/usr/bin/env bash
# Makes the diary running on this machine (port 8093) reachable from a phone
# over HTTPS with `tailscale serve`, so the phone can use the microphone. The
# phone must be in the same tailnet. Ctrl+C stops serving.
#
# Start the app first with a built frontend: scripts/dev-local.sh, or
# make build && TAGEBUCH_LISTEN_ADDR=127.0.0.1:8093 ./tagebuch. `make dev`
# serves the frontend from Vite on :5173, not from :8093.
set -euo pipefail

port=${TAGEBUCH_PORT:-8093}

if command -v curl >/dev/null 2>&1 && ! curl -fsS -o /dev/null --max-time 3 "http://127.0.0.1:$port/" 2>/dev/null; then
  echo "Nothing answers on http://127.0.0.1:$port – start the diary first (see the top of $0)." >&2
  exit 1
fi

if ! command -v tailscale >/dev/null 2>&1; then
  cat >&2 <<EOF
tailscale is not installed. Ways to reach http://127.0.0.1:$port from a phone over HTTPS:

  - Tailscale (no public domain needed): install it here and on the phone, log in to the same
    tailnet, enable MagicDNS and HTTPS certificates in the admin console (DNS page), then run
    this script again.
  - Any tunnel with HTTPS, e.g. cloudflared tunnel --url http://127.0.0.1:$port
  - A reverse proxy with a certificate in front of port $port (see README.md, "Running it").

Plain http://<this machine's IP>:$port does not work: phones only allow the microphone on HTTPS pages.
EOF
  exit 1
fi

if ! tailscale status >/dev/null 2>&1; then
  echo "tailscale is installed but not connected: run 'tailscale up' first." >&2
  exit 1
fi

cat <<EOF
Serving http://127.0.0.1:$port over HTTPS in your tailnet; open the https://….ts.net address printed
below on the phone (Tailscale has to be connected there too).

If this fails with "access denied", allow your user once: sudo tailscale set --operator=\$USER
If it asks to enable HTTPS, follow the link it prints (admin console, DNS page).

EOF
exec tailscale serve "http://127.0.0.1:$port"
