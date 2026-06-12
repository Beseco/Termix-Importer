"""Tests for the data models and OS detection."""

from termix_importer.models import (
    AuthType,
    ConnectionType,
    DiscoveredDevice,
    TermixHost,
)


def test_termix_host_serializes_with_aliases():
    host = TermixHost(
        name="test",
        ip="10.0.0.1",
        port=22,
        username="root",
        auth_type=AuthType.NONE,
        connection_type=ConnectionType.SSH,
        enable_ssh=True,
        tags=["linux"],
    )
    d = host.to_api_dict()
    assert d["authType"] == "none"
    assert d["connectionType"] == "ssh"
    assert d["enableSsh"] is True
    assert "auth_type" not in d


def test_rdp_host_serializes():
    host = TermixHost(
        name="win-dc",
        ip="10.0.0.10",
        port=3389,
        auth_type=AuthType.NONE,
        connection_type=ConnectionType.RDP,
        enable_rdp=True,
        rdp_user="admin",
        rdp_domain="CORP",
        rdp_ignore_cert=True,
    )
    d = host.to_api_dict()
    assert d["connectionType"] == "rdp"
    assert d["rdpUser"] == "admin"
    assert d["rdpDomain"] == "CORP"


def test_none_values_excluded():
    host = TermixHost(name="minimal", ip="10.0.0.1")
    d = host.to_api_dict()
    assert "rdpUser" not in d
    assert "rdpDomain" not in d
    assert "password" not in d


def test_discovered_device_os_detection():
    win = DiscoveredDevice(name="dc", ip="10.0.0.1", os_hint="Microsoft Windows Server 2022")
    assert win.is_windows()
    assert not win.is_linux()

    linux = DiscoveredDevice(name="web", ip="10.0.0.2", os_hint="Ubuntu 22.04 LTS")
    assert linux.is_linux()
    assert not linux.is_windows()

    unknown = DiscoveredDevice(name="x", ip="10.0.0.3", os_hint="FreeBSD 14")
    assert not unknown.is_windows()
    assert not unknown.is_linux()
