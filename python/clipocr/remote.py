"""Bounded HTTPS input with DNS and redirect checks."""

import os
import http.client
import ipaddress
import queue
import socket
import ssl
import threading
import time
from pathlib import PurePosixPath
from urllib.parse import unquote, urljoin, urlsplit

from .documents import read_bounded


TOTAL_TIMEOUT = 120
_DNS_SLOTS = threading.BoundedSemaphore(8)


def _remaining(deadline):
    remaining = deadline - time.monotonic()
    if remaining <= 0:
        raise TimeoutError("Remote download exceeded its time limit.")
    return remaining


def _resolve(host, deadline):
    result = queue.Queue(maxsize=1)

    def lookup():
        try:
            result.put(socket.getaddrinfo(host, 443, type=socket.SOCK_STREAM))
        except OSError as error:
            result.put(error)
        finally:
            _DNS_SLOTS.release()

    if not _DNS_SLOTS.acquire(timeout=_remaining(deadline)):
        raise TimeoutError("Remote DNS lookup exceeded its time limit.")
    try:
        threading.Thread(target=lookup, daemon=True).start()
    except BaseException:
        _DNS_SLOTS.release()
        raise
    try:
        addresses = result.get(timeout=_remaining(deadline))
    except queue.Empty as error:
        raise TimeoutError("Remote DNS lookup exceeded its time limit.") from error
    if isinstance(addresses, OSError):
        raise addresses
    return {item[4][0] for item in addresses}


class _PinnedHTTPS(http.client.HTTPSConnection):
    def __init__(self, host, address, deadline):
        super().__init__(
            host,
            timeout=min(15, _remaining(deadline)),
            context=ssl.create_default_context(),
        )
        self.address = address
        self.deadline = deadline
        self.timer = None

    def connect(self):
        connection = socket.create_connection(
            (self.address, 443), min(self.timeout, _remaining(self.deadline))
        )
        try:
            self.sock = self._context.wrap_socket(
                connection, server_hostname=self.host, do_handshake_on_connect=False
            )
            sock = self.sock

            def interrupt():
                try:
                    sock.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass

            self.timer = threading.Timer(_remaining(self.deadline), interrupt)
            self.timer.daemon = True
            self.timer.start()
            sock.do_handshake()
        except BaseException:
            connection.close()
            self.close()
            raise


def fetch(url, *, limit=None):
    if os.environ.get("CLIP_OFFLINE") == "1":
        raise ValueError("Offline mode blocks network requests.")
    deadline = time.monotonic() + TOTAL_TIMEOUT
    for _ in range(5):
        parts = urlsplit(url)
        if (
            parts.scheme != "https"
            or not parts.hostname
            or parts.username is not None
            or parts.password is not None
            or parts.port not in {None, 443}
        ):
            raise ValueError(
                "remote input requires a public HTTPS URL without credentials"
            )
        host = parts.hostname.encode("idna").decode("ascii")
        addresses = _resolve(host, deadline)
        if not addresses or not all(
            ipaddress.ip_address(address).is_global
            and not ipaddress.ip_address(address).is_multicast
            for address in addresses
        ):
            raise ValueError(
                "remote input must resolve exclusively to public addresses"
            )
        request_path = parts.path or "/"
        if parts.query:
            request_path += "?" + parts.query
        connection = _PinnedHTTPS(
            host, sorted(addresses, key=lambda addr: (":" in addr, addr))[0], deadline
        )
        try:
            connection.request(
                "GET",
                request_path,
                headers={"User-Agent": "Clip-Python", "Accept-Encoding": "identity"},
            )
            with connection.getresponse() as response:
                if response.status in (301, 302, 303, 307, 308):
                    location = response.getheader("Location")
                    if not location:
                        raise ValueError(
                            "remote redirect did not include a destination"
                        )
                    url = urljoin(url, location)
                    continue
                if response.status != 200:
                    raise ValueError(f"remote server returned HTTP {response.status}")
                content_type = (
                    response.getheader("Content-Type", "").split(";", 1)[0].lower()
                )
                if content_type in {
                    "application/javascript",
                    "text/javascript",
                    "image/svg+xml",
                }:
                    raise ValueError(f"unsupported remote content type: {content_type}")
                name = PurePosixPath(unquote(parts.path)).name
                data = (
                    read_bounded(response, limit)
                    if limit is not None
                    else read_bounded(response)
                )
                _remaining(deadline)
                return data, name
        except (OSError, http.client.HTTPException):
            _remaining(deadline)
            raise
        finally:
            if connection.timer is not None:
                connection.timer.cancel()
            connection.close()
    raise ValueError("remote input exceeded the redirect limit")
