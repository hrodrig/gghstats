#!/bin/sh
# preinst (nfpm "preinstall"): create the unprivileged gghstats system user/group
# required by contrib/systemd/gghstats.service (User=gghstats, Group=gghstats).
# Runs before files are unpacked so package-owned paths (/etc/gghstats/gghstats.env,
# /var/lib/gghstats) can be chowned to gghstats. Idempotent: safe on upgrade.
set -e

if ! getent group gghstats >/dev/null 2>&1; then
    if command -v groupadd >/dev/null 2>&1; then
        groupadd --system gghstats
    elif command -v addgroup >/dev/null 2>&1; then
        addgroup --system gghstats
    fi
fi

if ! getent passwd gghstats >/dev/null 2>&1; then
    nologin=/usr/sbin/nologin
    [ -x "$nologin" ] || nologin=/sbin/nologin
    [ -x "$nologin" ] || nologin=/bin/false
    if command -v useradd >/dev/null 2>&1; then
        useradd --system --gid gghstats --home-dir /var/lib/gghstats \
            --no-create-home --shell "$nologin" \
            --comment "gghstats service user" gghstats
    elif command -v adduser >/dev/null 2>&1; then
        adduser --system --ingroup gghstats --home /var/lib/gghstats \
            --no-create-home --shell "$nologin" gghstats
    fi
fi

exit 0
