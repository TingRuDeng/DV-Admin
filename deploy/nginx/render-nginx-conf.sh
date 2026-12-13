#!/bin/sh
set -eu

template="${NGINX_TEMPLATE:-/etc/nginx/dv-admin/nginx.conf.template}"
output="${NGINX_OUTPUT:-/etc/nginx/conf.d/default.conf}"
cidrs="${TRUSTED_PROXY_CIDRS:-}"
max_body_size="${NGINX_CLIENT_MAX_BODY_SIZE:-10m}"

case "$max_body_size" in
    *[!0-9kKmMgG]*)
        echo "NGINX_CLIENT_MAX_BODY_SIZE 含非法字符: $max_body_size" >&2
        exit 1
        ;;
esac
if ! printf '%s' "$max_body_size" | grep -Eq '^[1-9][0-9]*[kKmMgG]?$'; then
    echo "NGINX_CLIENT_MAX_BODY_SIZE 必须为正整数且可选单位 k/K/m/M/g/G: $max_body_size" >&2
    exit 1
fi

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
awk -v geo_file="$geo_lines" -v max_body_size="$max_body_size" '
    /__TRUSTED_PROXY_CIDR_LINES__/ {
        while ((getline line < geo_file) > 0) print line
        close(geo_file)
        next
    }
    /__CLIENT_MAX_BODY_SIZE__/ {
        gsub(/__CLIENT_MAX_BODY_SIZE__/, max_body_size)
        print
        next
    }
    { print }
' "$template" > "$output"

if [ "${NGINX_VALIDATE:-1}" = "1" ]; then
    nginx -t
fi
