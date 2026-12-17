#!/usr/bin/env bash
#
# Guided S1 recording. Walks the corpus in order, shows each sentence, records two takes per
# sentence into 16 kHz mono PCM16 WAV named <id>_take<N>.wav, and files them in the recordings
# folder. This automates the CAPTURE — ffmpeg, the naming, the placement — never the voice: the
# learner speaks every sentence, because real learner speech is what S1 measures.
#
# Usage:
#   ./record.sh                 MacBook mic (device 1), ~8 s per take
#   DEVICE=0 ./record.sh        iPhone mic
#   DURATION=6 ./record.sh      tighter takes
#   RECORDINGS=/path ./record.sh  a folder of your choosing
#
# At each prompt: Enter records (~DURATION seconds — speak within it), s skips, q quits.
# Compatible with the bash 3.2 that ships with macOS (no mapfile, no associative arrays).

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
CORPUS="${CORPUS:-$SCRIPT_DIR/corpus.json}"
RECORDINGS="${RECORDINGS:-$SCRIPT_DIR/recordings}"
DEVICE="${DEVICE:-1}"
DURATION="${DURATION:-8}"
FFMPEG="${FFMPEG:-ffmpeg}"

[ -f "$CORPUS" ] || { echo "record.sh: no corpus at $CORPUS" >&2; exit 1; }
command -v "$FFMPEG" >/dev/null 2>&1 || { echo "record.sh: ffmpeg not found" >&2; exit 1; }
command -v jq >/dev/null 2>&1 || { echo "record.sh: jq not found" >&2; exit 1; }
mkdir -p "$RECORDINGS" || { echo "record.sh: cannot create $RECORDINGS" >&2; exit 1; }

# WHY: the rows are read through process substitution, not a pipe, so the loop — and its
# counters — stay in this shell; the per-take prompt reads /dev/tty explicitly, because stdin
# is busy feeding the row loop.
rows() { jq -r '.sentences[] | "\(.id)\t\(.category)\t\(.spoken)"' "$CORPUS"; }

echo "S1 guided recording"
echo "  mic device: $DEVICE   take length: ~${DURATION}s   folder: $RECORDINGS"
echo "  Say each sentence EXACTLY as written — errors included. Two takes each."
echo "  (DEVICE=0 for the iPhone mic, DURATION=n to tighten — see the README.)"
echo

recorded=0
skipped=0
done_q=0
while IFS=$'\t' read -r id category spoken; do
    [ -n "$id" ] || continue
    echo "── $id  ($category) ──"
    echo "   say:  $spoken"
    for take in 1 2; do
        while true; do
            read -r -p "   Enter = record take$take (~${DURATION}s) · s = skip · q = quit: " resp < /dev/tty
            case "$resp" in
                q | Q) done_q=1; break ;;
                s | S)
                    echo "   skipped ${id}_take${take}"
                    skipped=$((skipped + 1))
                    break
                    ;;
                *)
                    out="$RECORDINGS/${id}_take${take}.wav"
                    echo "   recording — speak now…"
                    # WHY: -t bounds the capture and guarantees a finalized file; audio-only
                    # avfoundation starts at once, so no start keypress is needed (verified).
                    if "$FFMPEG" -hide_banner -loglevel error -f avfoundation -i ":$DEVICE" \
                        -ar 16000 -ac 1 -c:a pcm_s16le -t "$DURATION" "$out"; then
                        echo "   saved ${id}_take${take}.wav"
                        recorded=$((recorded + 1))
                    else
                        echo "   RECORDING FAILED for ${id}_take${take} — mic busy or no permission?" >&2
                    fi
                    break
                    ;;
            esac
        done
        [ "$done_q" -eq 1 ] && break
    done
    [ "$done_q" -eq 1 ] && break
done < <(rows)

echo
echo "── summary ──"
missing=0
while IFS=$'\t' read -r id category spoken; do
    [ -n "$id" ] || continue
    for take in 1 2; do
        f="$RECORDINGS/${id}_take${take}.wav"
        if [ -f "$f" ]; then
            echo "   ok       ${id}_take${take}.wav"
        else
            echo "   MISSING  ${id}_take${take}.wav"
            missing=$((missing + 1))
        fi
    done
done < <(rows)

echo
echo "recorded: $recorded · skipped or missing: $missing"
if [ "$missing" -eq 0 ]; then
    echo "All takes present — tell the agent the folder: $RECORDINGS"
else
    echo "Some takes are missing; record them before the harness runs (it refuses gaps silently)."
fi
[ "$done_q" -eq 1 ] && echo "(you quit early — the summary above shows what is still missing.)"
exit 0