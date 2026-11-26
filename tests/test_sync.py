"""Tests for the GUI-independent sync engine."""

from termix_importer import sync
from termix_importer.import_profile import ImportProfile
from termix_importer.models import AuthType, ConnectionType, DiscoveredDevice, ImportResult


def _dev(name, ip, os_hint="Ubuntu Linux", **meta):
    return DiscoveredDevice(name=name, ip=ip, os_hint=os_hint, metadata=meta)


def test_source_folder_prefers_rdm_then_folder_then_node():
    assert sync.source_folder_of(_dev("a", "1", rdm_group="G", folder_path="F")) == "G"
    assert sync.source_folder_of(_dev("a", "1", folder_path="F", node="N")) == "F"
    assert sync.source_folder_of(_dev("a", "1", node="N")) == "N"
    assert sync.source_folder_of(_dev("a", "1")) == ""


def test_build_hosts_applies_folder_mapping_and_source_tag():
    profile = ImportProfile(name="p", source_type="vmware",
                            folder_mapping={"DC/Linux": "Server\\Linux", "DC/Empty": ""})
    devices = [
        _dev("web", "10.0.0.1", folder_path="DC/Linux"),
        _dev("db", "10.0.0.2", folder_path="DC/Empty"),
        _dev("win", "10.0.0.3", os_hint="Microsoft Windows Server", folder_path="DC/Other"),
    ]
    hosts = sync.build_hosts(devices, profile, {})
    assert hosts[0].folder == "Server\\Linux"
    assert hosts[1].folder == "DC/Empty"  # empty mapping keeps source folder
    assert hosts[2].folder == "DC/Other"
    assert hosts[2].connection_type == ConnectionType.RDP
    assert "vmware" in hosts[0].tags


def test_build_plan_classifies_new_update_unchanged():
    profile = ImportProfile(name="p", source_type="csv")
    hosts = sync.build_hosts([
        _dev("a", "10.0.0.1", folder_path="X"),
        _dev("b", "10.0.0.2", folder_path="Y"),
        _dev("c", "10.0.0.3", folder_path="Z"),
    ], profile, {})
    existing = [
        {"id": 1, "ip": "10.0.0.2", "folder": "Old"},
        {"id": 2, "ip": "10.0.0.3", "folder": "Z"},
    ]
    plan = sync.build_plan(hosts, existing)
    actions = [i.action for i in plan.items]
    assert actions == [sync.Action.NEW, sync.Action.UPDATE, sync.Action.UNCHANGED]
    assert plan.items[1].changes == {"folder": ("Old", "Y")}
    assert plan.count(sync.Action.NEW) == 1
    assert "1 neu" in plan.summary() and "3 gesamt" in plan.summary()


def test_build_plan_treats_missing_folder_as_empty():
    hosts = sync.build_hosts([_dev("a", "10.0.0.1")], ImportProfile("p", "csv"), {})
    plan = sync.build_plan(hosts, [{"ip": "10.0.0.1", "folder": None}])
    assert plan.items[0].action == sync.Action.UNCHANGED


def test_credential_for_falls_back_to_global_default():
    profile = ImportProfile("p", "csv", credential_rules={"_default_windows": "WinAdmin"})
    hosts = sync.build_hosts([_dev("l", "1"), _dev("w", "2", os_hint="Windows 11")], profile, {})
    cfg = {"credential_name": "Global"}
    assert sync.credential_for(hosts[0], profile, cfg) == "Global"
    assert sync.credential_for(hosts[1], profile, cfg) == "WinAdmin"


class FakeClient:
    def __init__(self, creds=None, roles=None, hosts=None):
        self.creds = creds or {}
        self.roles = roles or []
        self.hosts = hosts or []
        self.imported = None
        self.shared = []
        self.cred_lookups = 0

    def resolve_credential_name(self, name):
        self.cred_lookups += 1
        return self.creds.get(name)

    def bulk_import(self, hosts, overwrite=False):
        self.imported = (list(hosts), overwrite)
        return ImportResult(success=len(hosts))

    def list_roles(self):
        return self.roles

    def list_hosts(self):
        return self.hosts

    def share_host_with_role(self, host_id, role_id):
        self.shared.append((host_id, role_id))
        return True


def test_execute_plan_assigns_credentials_imports_and_shares():
    profile = ImportProfile("p", "csv", credential_rules={"_default_linux": "Admin"},
                            share_roles=["Ops"])
    hosts = sync.build_hosts([
        _dev("a", "10.0.0.1"), _dev("b", "10.0.0.2"), _dev("w", "10.0.0.3", os_hint="Windows"),
    ], profile, {})
    plan = sync.build_plan(hosts, [])
    client = FakeClient(
        creds={"Admin": 7},
        roles=[{"id": 3, "name": "Ops"}, {"id": 4, "name": "Other"}],
        hosts=[{"id": 11, "ip": "10.0.0.1"}, {"id": 12, "ip": "10.0.0.2"}],
    )
    statuses = []
    outcome = sync.execute_plan(plan, client, profile, {}, on_status=statuses.append)

    imported, overwrite = client.imported
    assert overwrite is True and len(imported) == 3
    assert imported[0].auth_type == AuthType.CREDENTIAL and imported[0].credential_id == 7
    assert imported[2].auth_type == AuthType.NONE  # RDP hosts get no SSH credential
    assert client.cred_lookups == 1  # cached per name
    assert client.shared == [(11, 3), (12, 3)]
    assert outcome.shared == 2
    assert profile.last_import
    assert "3 neu" in outcome.message() and "2 Hosts geteilt" in outcome.message()
    assert statuses == ["Teile mit Roles…"]


def test_execute_plan_skips_sharing_without_roles():
    profile = ImportProfile("p", "csv")
    plan = sync.build_plan(sync.build_hosts([_dev("a", "1")], profile, {}), [])
    client = FakeClient(roles=[{"id": 1, "name": "Ops"}])
    outcome = sync.execute_plan(plan, client, profile, {})
    assert client.shared == [] and outcome.shared == 0
