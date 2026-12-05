#!/bin/sh
# postinst: ensure dedicated gghstats user/group and data/env ownership.
set -e

if ! getent group gghstats >/dev/null 2>&1; then
	groupadd --system gghstats
fi
if ! getent passwd gghstats >/dev/null 2>&1; then
	useradd --system --gid gghstats --home-dir /var/lib/gghstats \
		--shell /usr/sbin/nologin --comment "gghstats daemon" gghstats
fi

install -d -o gghstats -g gghstats -m 0700 /var/lib/gghstats

if [ -f /etc/gghstats/gghstats.env ]; then
	chown root:gghstats /etc/gghstats/gghstats.env
	chmod 0640 /etc/gghstats/gghstats.env
fi

if command -v systemctl >/dev/null 2>&1; then
	systemctl daemon-reload 2>/dev/null || true
fi
