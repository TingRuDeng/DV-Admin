#!/bin/sh
set -eu

template="${NGINX_TEMPLATE:-/etc/nginx/dv-admin/nginx.conf.template}"
output="${NGINX_OUTPUT:-/etc/nginx/conf.d/default.conf}"
cidrs="${TRUSTED_PROXY_CIDRS:-}"

geo_lines="$(mktemp)"
trap 'rm -f "$geo_lines"' EXIT

for cidr in $(printf '%s' "$cidrs" | tr ',' ' '); do
    case "$cidr" in
        *[!0-9A-Fa-f:./]*)
            echo "TRUSTED_PROXY_CIDRS 含非法字符: $cidr" >&2
            exit 1
            ;;
    esac
    printf '    %s 1;\n' "$cidr" >> "$geo_lines"
done

mkdir -p "$(dirname "$output")"
awk -v geo_file="$geo_lines" '
    /__TRUSTED_PROXY_CIDR_LINES__/ {
        while ((getline line < geo_file) > 0) print line
        close(geo_file)
        next
    }
    { print }
' "$template" > "$output"

if [ "${NGINX_VALIDATE:-1}" = "1" ]; then
    nginx -t
fi
