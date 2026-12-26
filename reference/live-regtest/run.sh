#!/usr/bin/env bash
set -euo pipefail

usage() { echo "usage: $0 [--prepare-only] /path/to/pinned/rgb-tests /path/to/rgb11" >&2; exit 2; }
die() { echo "$*" >&2; exit 1; }
prepare_only=0
if [[ ${1-} == --prepare-only ]]; then prepare_only=1; shift; fi
[[ $# -eq 2 ]] || usage
source_dir=$(cd "$(dirname "$0")" && pwd -P)
official=$(cd "$1" && pwd -P)
go_source=$(cd "$2" && pwd -P)
test -r "$go_source/go.mod" || die "Go module is missing"
expected=$(head -n 1 "$source_dir/rc4-revision.txt")
[[ "$(git -C "$official" rev-parse HEAD)" == "$expected" ]] || die "upstream commit mismatch"
[[ -z "$(git -C "$official" status --porcelain --untracked-files=no --ignore-submodules=none)" ]] || die "need an unmodified upstream checkout, including submodules"
while read -r sha submodule _; do
    [[ "${#sha}" == 40 && -n "$submodule" ]] || die "malformed submodule manifest"
    [[ "$(git -C "$official/$submodule" rev-parse HEAD)" == "$sha" ]] || die "submodule mismatch: $submodule"
done < <(tail -n +2 "$source_dir/rc4-revision.txt")
scratch=$(mktemp -d "${TMPDIR:-/tmp}/rgb-rc4-live.XXXXXX")
scratch=$(cd "$scratch" && pwd -P)
echo "Isolated run directory: $scratch"
mkdir -p "$scratch"/{tests,evidence}
cp "$official"/{Cargo.toml,Cargo.lock} "$scratch/"
cp "$official/tests/start_services.sh" "$source_dir/tests/luna_interop.rs" "$scratch/tests/"
if [[ -f "$official/tests/esplora-private-nodes.conf" ]]; then
    cp "$official/tests/esplora-private-nodes.conf" "$scratch/tests/"
fi
ln -s "$official/tests/utils" "$scratch/tests/utils"
while read -r _ submodule _; do
    ln -s "$official/$submodule" "$scratch/$submodule"
done < <(tail -n +2 "$source_dir/rc4-revision.txt")
sed -E -e 's/-fallbackfee=0\.0002/-fallbackfee=0.0002 -rpcmaxconnections=32/g' \
       -e 's/^([[:space:]]*-[[:space:]])([0-9]+:[0-9]+)$/\1"127.0.0.1:\2"/' \
       "$official/tests/compose.yaml" >"$scratch/tests/compose.yaml"
[[ "$(grep -c -- '-rpcmaxconnections=32' "$scratch/tests/compose.yaml")" == 5 ]] || die "unexpected fixture command schema"
! grep -Eq '^[[:space:]]*-[[:space:]]+[0-9]+:[0-9]+' "$scratch/tests/compose.yaml" || die "found unbound host port"
cp "$source_dir/rc4-revision.txt" "$scratch/evidence/rust-revision.txt"
if [[ "$prepare_only" == 1 ]]; then
    echo "PIN/PREPARE SMOKE ONLY: no Docker, no chain, no interoperability claim."
    exit 0
fi
[[ "$(uname -s)" == Linux ]] || die "the official startup script requires Linux"
for cmd in cargo docker go git python3 sha256sum ss timeout; do command -v "$cmd" >/dev/null || die "missing required command: $cmd"; done
[[ "$(docker context inspect -f '{{.Endpoints.docker.Host}}')" == unix://* && "${DOCKER_HOST:-unix://}" == unix://* ]] ||
    die "local Docker Unix socket required"
unset COMPOSE_FILE COMPOSE_PROFILES COMPOSE_ENV_FILES SKIP_INIT
export COMPOSE_DISABLE_ENV_FILE=1 INDEXER=electrum
export CARGO_TARGET_DIR="$scratch/target" EVIDENCE_DIR="$scratch/evidence"
export COMPOSE_PROJECT_NAME="rgb-rc4-live-$(basename "$scratch" | tr '[:upper:].' '[:lower:]-')"
cd "$scratch"
started=0
cleanup() {
    local old=$? remaining=0
    if [[ "$started" == 1 ]]; then
        docker compose -f tests/compose.yaml --profile '*' down -v --remove-orphans \
            >"$EVIDENCE_DIR/cleanup.log" 2>&1 || remaining=1
        for list in 'ps -aq' 'network ls -q' 'volume ls -q'; do
            # Intentional split of the three fixed docker subcommands above.
            # shellcheck disable=SC2086
            [[ -z "$(docker $list --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME")" ]] || remaining=1
        done
        if [[ "$remaining" == 1 ]]; then echo "fixture cleanup incomplete: $COMPOSE_PROJECT_NAME" >&2; old=1; fi
    fi
    trap - EXIT
    exit "$old"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
for list in 'ps -aq' 'network ls -q' 'volume ls -q'; do
    # shellcheck disable=SC2086
    resources=$(docker $list --filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME") || die "cannot check fixture project ownership"
    [[ -z "$resources" ]] || die "fixture project name already in use: $COMPOSE_PROJECT_NAME"
done
docker compose -f tests/compose.yaml --profile electrum config --quiet
(
    cd "$go_source"
    export CGO_ENABLED=0
    go build -o "$scratch/go-interop" "$source_dir/main.go"
    {
        printf '%s\n' "$PWD/go.mod" "$PWD/go.sum"
        go list -deps -f '{{if .Module}}{{if eq .Module.Path "github.com/sat20-labs/rgb11"}}{{ $d := .Dir }}{{range .GoFiles}}{{printf "%s/%s\n" $d .}}{{end}}{{range .EmbedFiles}}{{printf "%s/%s\n" $d .}}{{end}}{{end}}{{end}}' "$source_dir/main.go"
    } | sed '/^$/d' | LC_ALL=C sort -u | while read -r f; do sha256sum "${f#"$PWD/"}"; done >"$EVIDENCE_DIR/go-source.sha256"
    git rev-parse HEAD >"$EVIDENCE_DIR/go-revision.txt"
)
# Prepare builds before starting the chain so the fixture needn't idle during compilation.
( cd "$official/rgb-api" && cargo build --locked -p rgb-cmd --bin rgb ) 2>&1 | tee "$EVIDENCE_DIR/official-cli-build.log"
cargo test --locked --test luna_interop --no-run
started=1
timeout 240 cargo test --locked --offline --test luna_interop -- --exact rust_to_go_live --nocapture \
    2>&1 | tee "$EVIDENCE_DIR/rust-to-go-source.log"
./go-interop "$EVIDENCE_DIR" 2>&1 | tee "$EVIDENCE_DIR/rust-to-go-validation.log"
SKIP_INIT=1 timeout 120 cargo test --locked --offline --test luna_interop -- --exact go_to_rust_live --nocapture \
    2>&1 | tee "$EVIDENCE_DIR/go-to-rust-wallet.log"
bin="$CARGO_TARGET_DIR/debug/rgb"
"$bin" --version | tee "$EVIDENCE_DIR/official-cli-version.txt"
grep -Fx 'rgb-cmd 0.11.2-rc.4' "$EVIDENCE_DIR/official-cli-version.txt" || die "unexpected RGB CLI version"
sha256sum "$bin" "$official/rgb-api/Cargo.lock" >> "$EVIDENCE_DIR/official-cli-version.txt"
"$bin" -d "$scratch/cli-stock" -n regtest import "$official/rgb-api/cli/tests/fixtures/NonInflatableAsset.rgb" \
    >"$EVIDENCE_DIR/official-cli-import.log" 2>&1
for file in rust-to-go-transfer go-origin-transfer; do
    log="$EVIDENCE_DIR/official-cli-$file.log"
    "$bin" -d "$scratch/cli-stock" -n regtest --electrum=127.0.0.1:50001 validate "$EVIDENCE_DIR/$file.rgb" \
        >"$log" 2>&1
    grep -Fx 'The provided consignment is valid' "$log"
    if grep -iq 'unknown to the indexer' "$log"; then die "unconfirmed CLI validation: $file"; fi
done
python3 "$source_dir/capture_chain.py" "$EVIDENCE_DIR"
echo "Live NIA wallet interoperability plus independent CLI validation passed; inspect $EVIDENCE_DIR after scoped cleanup."
