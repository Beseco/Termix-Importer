"""Secret storage in the Windows Credential Manager (stdlib only, via ctypes).

Secrets are stored as generic credentials named ``TermixExplorer/<key>``.
On non-Windows systems :data:`STORE` is a no-op store (``available`` is False),
and callers fall back to the plain config file.
"""

from __future__ import annotations

import sys

TARGET_PREFIX = "TermixExplorer/"


class NullStore:
    available = False

    def get(self, key: str) -> str | None:
        return None

    def set(self, key: str, value: str) -> None:
        raise RuntimeError("No secret store available")

    def delete(self, key: str) -> None:
        pass


class MemoryStore:
    """In-memory store — used by tests."""

    available = True

    def __init__(self):
        self.data: dict[str, str] = {}

    def get(self, key: str) -> str | None:
        return self.data.get(key)

    def set(self, key: str, value: str) -> None:
        self.data[key] = value

    def delete(self, key: str) -> None:
        self.data.pop(key, None)


class WindowsCredentialStore:
    available = True

    CRED_TYPE_GENERIC = 1
    CRED_PERSIST_LOCAL_MACHINE = 2
    ERROR_NOT_FOUND = 1168

    def __init__(self):
        import ctypes
        from ctypes import wintypes

        class CREDENTIALW(ctypes.Structure):
            _fields_ = [
                ("Flags", wintypes.DWORD),
                ("Type", wintypes.DWORD),
                ("TargetName", wintypes.LPWSTR),
                ("Comment", wintypes.LPWSTR),
                ("LastWritten", wintypes.FILETIME),
                ("CredentialBlobSize", wintypes.DWORD),
                ("CredentialBlob", ctypes.POINTER(ctypes.c_ubyte)),
                ("Persist", wintypes.DWORD),
                ("AttributeCount", wintypes.DWORD),
                ("Attributes", ctypes.c_void_p),
                ("TargetAlias", wintypes.LPWSTR),
                ("UserName", wintypes.LPWSTR),
            ]

        self._ct = ctypes
        self._CRED = CREDENTIALW
        adv = ctypes.WinDLL("advapi32", use_last_error=True)

        self._read = adv.CredReadW
        self._read.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD,
                               ctypes.POINTER(ctypes.POINTER(CREDENTIALW))]
        self._read.restype = wintypes.BOOL

        self._write = adv.CredWriteW
        self._write.argtypes = [ctypes.POINTER(CREDENTIALW), wintypes.DWORD]
        self._write.restype = wintypes.BOOL

        self._delete = adv.CredDeleteW
        self._delete.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD]
        self._delete.restype = wintypes.BOOL

        self._free = adv.CredFree
        self._free.argtypes = [ctypes.c_void_p]
        self._free.restype = None

    def get(self, key: str) -> str | None:
        ct = self._ct
        pcred = ct.POINTER(self._CRED)()
        if not self._read(TARGET_PREFIX + key, self.CRED_TYPE_GENERIC, 0, ct.byref(pcred)):
            err = ct.get_last_error()
            if err == self.ERROR_NOT_FOUND:
                return None
            raise OSError(err, f"CredReadW failed for {key}")
        try:
            cred = pcred.contents
            blob = ct.string_at(cred.CredentialBlob, cred.CredentialBlobSize)
            return blob.decode("utf-16-le")
        finally:
            self._free(pcred)

    def set(self, key: str, value: str) -> None:
        ct = self._ct
        blob = value.encode("utf-16-le")
        buf = (ct.c_ubyte * len(blob)).from_buffer_copy(blob) if blob else None
        cred = self._CRED()
        cred.Type = self.CRED_TYPE_GENERIC
        cred.TargetName = TARGET_PREFIX + key
        cred.CredentialBlobSize = len(blob)
        cred.CredentialBlob = ct.cast(buf, ct.POINTER(ct.c_ubyte)) if buf else None
        cred.Persist = self.CRED_PERSIST_LOCAL_MACHINE
        cred.UserName = key
        if not self._write(ct.byref(cred), 0):
            raise OSError(ct.get_last_error(), f"CredWriteW failed for {key}")

    def delete(self, key: str) -> None:
        ct = self._ct
        if not self._delete(TARGET_PREFIX + key, self.CRED_TYPE_GENERIC, 0):
            err = ct.get_last_error()
            if err != self.ERROR_NOT_FOUND:
                raise OSError(err, f"CredDeleteW failed for {key}")


def _default_store():
    if sys.platform == "win32":
        try:
            return WindowsCredentialStore()
        except (OSError, AttributeError):
            pass
    return NullStore()


STORE = _default_store()
