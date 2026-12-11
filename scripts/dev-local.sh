#!/usr/bin/env bash
# Starts whisper.cpp on the GPU (Vulkan) and the diary on this machine for
# testing. Reads TAGEBUCH_ADMIN_PASSWORD (and optionally TAGEBUCH_ADMIN_USER)
# for the first account from .env in the repository root.
set -euo pipefail
cd "$(dirname "$0")/.."

WHISPER_DIR=${WHISPER_DIR:-$HOME/.local/share/whisper.cpp}
WHISPER_MODEL=${WHISPER_MODEL:-$WHISPER_DIR/models/ggml-large-v3-turbo.bin}

set -a
. ./.env
set +a

[[ -x tagebuch && -z "$(find cmd internal web/src -newer tagebuch -print -quit)" ]] || make build

# --convert lets whisper-server read the WebM/MP4 recordings via ffmpeg; it
# only understands WAV on its own.
"$WHISPER_DIR/build/bin/whisper-server" -m "$WHISPER_MODEL" -l de \
  --host 127.0.0.1 --port 8771 --inference-path /v1/audio/transcriptions --convert &
whisper=$!
trap 'kill $whisper' EXIT

TAGEBUCH_STT_URL=http://127.0.0.1:8771 TAGEBUCH_LISTEN_ADDR=${TAGEBUCH_LISTEN_ADDR:-127.0.0.1:8093} ./tagebuch
