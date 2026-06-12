import sys
sys.path.insert(0, "src")

from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider

class Helper(Provider):
    def discover(self):
        return []

devices = [
    DiscoveredDevice(name="test-linux", ip="10.0.0.1", os_hint="Ubuntu 22.04"),
    DiscoveredDevice(name="test-win", ip="10.0.0.2", os_hint="Microsoft Windows Server 2022"),
    DiscoveredDevice(name="test-unknown", ip="10.0.0.3", os_hint=""),
]

h = Helper()
hosts = h.to_termix_hosts(devices, ssh_user="admin", rdp_user="administrator", folder="Test")
for host in hosts:
    print(f"{host.name:20s} {host.ip:15s} {host.connection_type.value:5s} port={host.port}")

print(f"\n{len(hosts)} hosts converted")
