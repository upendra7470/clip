"""Bounded HTTPS input with DNS and redirect checks."""

import http.client
import ipaddress
import socket
import ssl
from pathlib import PurePosixPath
from urllib.parse import unquote, urljoin, urlsplit

from .documents import read_bounded


class _PinnedHTTPS(http.client.HTTPSConnection):
    def __init__(self, host, address, timeout):
        super().__init__(host, timeout=timeout, context=ssl.create_default_context())
        self.address = address

    def connect(self):
        connection = socket.create_connection((self.address, 443), self.timeout)
        try:
            self.sock = self._context.wrap_socket(connection, server_hostname=self.host)
        except BaseException:
            connection.close()
            raise


def fetch(url, *, limit=None):
    for _ in range(5):
        parts = urlsplit(url)
        if (parts.scheme != "https" or not parts.hostname or parts.username is not None
                or parts.password is not None or parts.port not in {None, 443}):
            raise ValueError("remote input requires a public HTTPS URL without credentials")
        host = parts.hostname.encode("idna").decode("ascii")
        addresses = {item[4][0] for item in socket.getaddrinfo(host, 443, type=socket.SOCK_STREAM)}
        if not addresses or not all(ipaddress.ip_address(address).is_global and not ipaddress.ip_address(address).is_multicast for address in addresses):
            raise ValueError("remote input must resolve exclusively to public addresses")
        request_path = parts.path or "/"
        if parts.query:
            request_path += "?" + parts.query
        connection = _PinnedHTTPS(host, sorted(addresses, key=lambda addr: (":" in addr, addr))[0], 15)
        try:
            connection.request("GET", request_path, headers={"User-Agent": "Clip-Python", "Accept-Encoding": "identity"})
            with connection.getresponse() as response:
                if response.status in (301, 302, 303, 307, 308):
                    location = response.getheader("Location")
                    if not location:
                        raise ValueError("remote redirect did not include a destination")
                    url = urljoin(url, location)
                    continue
                if response.status != 200:
                    raise ValueError(f"remote server returned HTTP {response.status}")
                content_type = response.getheader("Content-Type", "").split(";", 1)[0].lower()
                if content_type in {"application/javascript", "text/javascript", "image/svg+xml"}:
                    raise ValueError(f"unsupported remote content type: {content_type}")
                name = PurePosixPath(unquote(parts.path)).name
                return (read_bounded(response, limit) if limit is not None else read_bounded(response)), name
        finally:
            connection.close()
    raise ValueError("remote input exceeded the redirect limit")
