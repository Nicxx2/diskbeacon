#!/bin/sh
# A private trial. Only newly created fixture directories are monitored.
set -eu
umask 077
cd "$(dirname "$0")"
case "$(uname -s)/$(uname -m)" in
  Linux/x86_64) arch=amd64 ;;
  Linux/aarch64|Linux/arm64) arch=arm64 ;;
  *) echo "This build requires Linux AMD64 or ARM64." >&2; exit 1 ;;
esac
run_dir=$(mktemp -d /tmp/diskbeacon-trial.XXXXXXXX)
exe="$PWD/bin/diskbeacon-linux-$arch"
if [ ! -x "$exe" ]; then
  exe="$run_dir/diskbeacon"
  go build -buildvcs=false -o "$exe" ./cmd/diskbeacon
fi
mkdir -p "$run_dir/volume/Photos" "$run_dir/volume/Documents" "$run_dir/state"
printf '%s\n' 'Sample file for a local DiskBeacon trial' > "$run_dir/volume/Photos/example.txt"
printf '%s\n' 'Sample notes' > "$run_dir/volume/Documents/notes.txt"
cat > "$run_dir/config.json" <<EOF
{"Server":"Local trial","Volumes":[{"ID":"trial","Name":"Trial storage","Path":"$run_dir/volume"}]}
EOF
echo "Open http://127.0.0.1:8787 after the server starts."
echo "Read your one-time setup code locally from another terminal with"
echo "  cat $run_dir/state/admin.key"
echo "Stop with Ctrl+C. Your private trial files stay in $run_dir."
exec "$exe" -config "$run_dir/config.json" -data "$run_dir/state"
