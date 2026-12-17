#!/bin/sh
# WHY: the S1 harness consumes 16 kHz mono PCM16 WAV — the one shape the audio contract
# (app/voice/wav.go) accepts and whisper.cpp expects. Recordings arrive in whatever format the
# recorder produces; this normalizes them. Usage:
#   ./normalize.sh input.ext output.wav        # one file
#   ./normalize.sh <src-dir> <dst-dir>         # every file in a folder, batch
set -eu

[ $# -eq 2 ] || { echo "usage: normalize.sh <input-file-or-dir> <output.wav-or-dir>" >&2; exit 2; }

to_wav() {
    ffmpeg -y -loglevel error -i "$1" -ar 16000 -ac 1 -c:a pcm_s16le "$2"
}

if [ -d "$1" ]; then
    mkdir -p "$2"
    count=0
    for f in "$1"/*; do
        [ -f "$f" ] || continue
        base=$(basename "$f")
        name=${base%.*}
        to_wav "$f" "$2/$name.wav"
        count=$((count + 1))
    done
    echo "normalized $count file(s) into $2"
else
    to_wav "$1" "$2"
    echo "normalized $1 into $2"
fi