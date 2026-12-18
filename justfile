dev:
    go tool mygo dev

dev-systemd:
    #!/usr/bin/env bash
    set -euo pipefail
    if command -v systemd-run >/dev/null 2>&1 && systemctl --user is-active --quiet default.target; then
        systemd-run --user --scope -p CPUQuota=50% -p MemoryMax=200M -- just dev-raw
    else
        just dev-raw
    fi

test:
    which gotestsum 2>/dev/null >/dev/null || go test -v ./... && gotestsum
