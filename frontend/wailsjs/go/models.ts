export namespace applock {
	
	export class State {
	    locked: boolean;
	    reason: string;
	    since: string;
	    method: string;
	    waitSecs: number;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.locked = source["locked"];
	        this.reason = source["reason"];
	        this.since = source["since"];
	        this.method = source["method"];
	        this.waitSecs = source["waitSecs"];
	    }
	}

}

export namespace engine {
	
	export class Change {
	    field: string;
	    old: string;
	    new: string;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field = source["field"];
	        this.old = source["old"];
	        this.new = source["new"];
	    }
	}
	export class Item {
	    action: string;
	    key: string;
	    device?: sources.Device;
	    desired?: termix.Host;
	    existing?: termix.Host;
	    changes: Change[];
	    credential: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.key = source["key"];
	        this.device = this.convertValues(source["device"], sources.Device);
	        this.desired = this.convertValues(source["desired"], termix.Host);
	        this.existing = this.convertValues(source["existing"], termix.Host);
	        this.changes = this.convertValues(source["changes"], Change);
	        this.credential = source["credential"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Plan {
	    profileId: string;
	    target: string;
	    items: Item[];
	    counts: Record<string, number>;
	    folders: string[];
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profileId = source["profileId"];
	        this.target = source["target"];
	        this.items = this.convertValues(source["items"], Item);
	        this.counts = source["counts"];
	        this.folders = source["folders"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace filexfer {
	
	export class Entry {
	    name: string;
	    path: string;
	    dir: boolean;
	    link: boolean;
	    size: number;
	    mode: string;
	    modified: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.dir = source["dir"];
	        this.link = source["link"];
	        this.size = source["size"];
	        this.mode = source["mode"];
	        this.modified = source["modified"];
	    }
	}

}

export namespace hostsource {
	
	export class ExportInfo {
	    keyId: string;
	    createdAt: string;
	    expiresAt: string;
	    expired: boolean;
	    keySource: string;
	    previousAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.keyId = source["keyId"];
	        this.createdAt = source["createdAt"];
	        this.expiresAt = source["expiresAt"];
	        this.expired = source["expired"];
	        this.keySource = source["keySource"];
	        this.previousAt = source["previousAt"];
	    }
	}
	export class HostCredential {
	    id: number;
	    name: string;
	    kind: string;
	    usable: boolean;
	    reason?: string;
	    username?: string;
	
	    static createFrom(source: any = {}) {
	        return new HostCredential(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.usable = source["usable"];
	        this.reason = source["reason"];
	        this.username = source["username"];
	    }
	}
	export class HostAccess {
	    connect: boolean;
	    manage: boolean;
	    account?: string;
	    domain?: string;
	    tier: number;
	    reason?: string;
	    credential?: HostCredential;
	
	    static createFrom(source: any = {}) {
	        return new HostAccess(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connect = source["connect"];
	        this.manage = source["manage"];
	        this.account = source["account"];
	        this.domain = source["domain"];
	        this.tier = source["tier"];
	        this.reason = source["reason"];
	        this.credential = source["credential"] ? new HostCredential(source["credential"]) : undefined;
	    }
	}
	export class SyncStatusInfo {
	    state: string;
	    time: string;
	    profiles: number;
	    failed: number;
	    results: serversync.StatusProfile[];
	    detail: string;
	    savedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncStatusInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.time = source["time"];
	        this.profiles = source["profiles"];
	        this.failed = source["failed"];
	        this.results = this.convertValues(source["results"], serversync.StatusProfile);
	        this.detail = source["detail"];
	        this.savedAt = source["savedAt"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace livestate {
	
	export class Disk {
	    mount: string;
	    type: string;
	    total: number;
	    used: number;
	    percent: number;
	
	    static createFrom(source: any = {}) {
	        return new Disk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mount = source["mount"];
	        this.type = source["type"];
	        this.total = source["total"];
	        this.used = source["used"];
	        this.percent = source["percent"];
	    }
	}
	export class Network {
	    name: string;
	    addresses: string[];
	    rx?: number;
	    tx?: number;
	
	    static createFrom(source: any = {}) {
	        return new Network(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.addresses = source["addresses"];
	        this.rx = source["rx"];
	        this.tx = source["tx"];
	    }
	}
	export class Temperature {
	    name: string;
	    celsius: number;
	
	    static createFrom(source: any = {}) {
	        return new Temperature(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.celsius = source["celsius"];
	    }
	}
	export class Usage {
	    total: number;
	    used: number;
	
	    static createFrom(source: any = {}) {
	        return new Usage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.used = source["used"];
	    }
	}
	export class State {
	    os: string;
	    kernel: string;
	    arch: string;
	    hostname: string;
	    uptime: number;
	    cpu?: number;
	    cores: number;
	    load: number[];
	    memory?: Usage;
	    swap?: Usage;
	    disks: Disk[];
	    networks: Network[];
	    temperatures: Temperature[];
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.os = source["os"];
	        this.kernel = source["kernel"];
	        this.arch = source["arch"];
	        this.hostname = source["hostname"];
	        this.uptime = source["uptime"];
	        this.cpu = source["cpu"];
	        this.cores = source["cores"];
	        this.load = source["load"];
	        this.memory = this.convertValues(source["memory"], Usage);
	        this.swap = this.convertValues(source["swap"], Usage);
	        this.disks = this.convertValues(source["disks"], Disk);
	        this.networks = this.convertValues(source["networks"], Network);
	        this.temperatures = this.convertValues(source["temperatures"], Temperature);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace localshell {
	
	export class Shell {
	    id: string;
	    name: string;
	    path: string;
	    admin: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Shell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.admin = source["admin"];
	    }
	}

}

export namespace logins {
	
	export class Profile {
	    name: string;
	    user: string;
	    domain: string;
	    method: string;
	    allowSave: boolean;
	    hasSecret: boolean;
	    keyId?: string;
	    keyType?: string;
	    keyFingerprint?: string;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.user = source["user"];
	        this.domain = source["domain"];
	        this.method = source["method"];
	        this.allowSave = source["allowSave"];
	        this.hasSecret = source["hasSecret"];
	        this.keyId = source["keyId"];
	        this.keyType = source["keyType"];
	        this.keyFingerprint = source["keyFingerprint"];
	    }
	}

}

export namespace main {
	
	export class CentralUpdateOffer {
	    file: string;
	    version: string;
	    current: string;
	
	    static createFrom(source: any = {}) {
	        return new CentralUpdateOffer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.version = source["version"];
	        this.current = source["current"];
	    }
	}
	export class CentralUpdateResult {
	    ok: boolean;
	    version: string;
	    message: string;
	    backup: string;
	    loginNeeded: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CentralUpdateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.version = source["version"];
	        this.message = source["message"];
	        this.backup = source["backup"];
	        this.loginNeeded = source["loginNeeded"];
	    }
	}
	export class CentralUpdateState {
	    supported: boolean;
	    version: string;
	    ready: boolean;
	    busy: boolean;
	    lastTime: string;
	    lastFrom: string;
	    lastTo: string;
	    lastOk: boolean;
	    lastMessage: string;
	
	    static createFrom(source: any = {}) {
	        return new CentralUpdateState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.version = source["version"];
	        this.ready = source["ready"];
	        this.busy = source["busy"];
	        this.lastTime = source["lastTime"];
	        this.lastFrom = source["lastFrom"];
	        this.lastTo = source["lastTo"];
	        this.lastOk = source["lastOk"];
	        this.lastMessage = source["lastMessage"];
	    }
	}
	export class CentralVersionInfo {
	    version: string;
	    outdated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CentralVersionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.outdated = source["outdated"];
	    }
	}
	
	export class BulkResult {
	    done: number;
	    failed: number;
	    firstError: string;
	
	    static createFrom(source: any = {}) {
	        return new BulkResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.done = source["done"];
	        this.failed = source["failed"];
	        this.firstError = source["firstError"];
	    }
	}
	export class TermixImportSource {
	    configured: boolean;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new TermixImportSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configured = source["configured"];
	        this.url = source["url"];
	    }
	}
	export class ExportKeyStatus {
	    fingerprint: string;
	    error: string;
	    admin: boolean;
	    adminFile: string;
	    adminFingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportKeyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fingerprint = source["fingerprint"];
	        this.error = source["error"];
	        this.admin = source["admin"];
	        this.adminFile = source["adminFile"];
	        this.adminFingerprint = source["adminFingerprint"];
	    }
	}
	export class FileListing {
	    path: string;
	    entries: filexfer.Entry[];
	
	    static createFrom(source: any = {}) {
	        return new FileListing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.entries = this.convertValues(source["entries"], filexfer.Entry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HostChange {
	    by: string;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new HostChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.by = source["by"];
	        this.at = source["at"];
	    }
	}
	export class HostHistory {
	    created?: HostChange;
	    changed?: HostChange;
	    imported: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HostHistory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.created = this.convertValues(source["created"], HostChange);
	        this.changed = this.convertValues(source["changed"], HostChange);
	        this.imported = source["imported"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HostsResult {
	    managedFolders: string[];
	    hosts: termix.Host[];
	    folders: string[];
	    server: string;
	    mode: string;
	    loginMethod: string;
	    account: string;
	    rememberDays: number;
	    access: Record<number, hostsource.HostAccess>;
	    fingerprint: string;
	    export?: hostsource.ExportInfo;
	    savedAt: string;
	    notice: string;
	    cause: string;
	    oldFolders: termix.FolderRename[];
	
	    static createFrom(source: any = {}) {
	        return new HostsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hosts = this.convertValues(source["hosts"], termix.Host);
	        this.folders = source["folders"];
	        this.managedFolders = source["managedFolders"];
	        this.server = source["server"];
	        this.mode = source["mode"];
	        this.loginMethod = source["loginMethod"];
	        this.account = source["account"];
	        this.rememberDays = source["rememberDays"];
	        this.access = this.convertValues(source["access"], hostsource.HostAccess, true);
	        this.fingerprint = source["fingerprint"];
	        this.export = this.convertValues(source["export"], hostsource.ExportInfo);
	        this.savedAt = source["savedAt"];
	        this.notice = source["notice"];
	        this.cause = source["cause"];
	        this.oldFolders = this.convertValues(source["oldFolders"], termix.FolderRename);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LoginPrompt {
	    profile: string;
	    found: boolean;
	    canRemember: boolean;
	    hint: string;
	
	    static createFrom(source: any = {}) {
	        return new LoginPrompt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = source["profile"];
	        this.found = source["found"];
	        this.canRemember = source["canRemember"];
	        this.hint = source["hint"];
	    }
	}
	export class LiveResult {
	    login: SSHResult;
	    state?: livestate.State;
	
	    static createFrom(source: any = {}) {
	        return new LiveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.login = this.convertValues(source["login"], SSHResult);
	        this.state = this.convertValues(source["state"], livestate.State);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SSHResult {
	    ok: boolean;
	    code: string;
	    message: string;
	    fingerprint: string;
	    user: string;
	    address: string;
	    teamHost: number;
	
	    static createFrom(source: any = {}) {
	        return new SSHResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.message = source["message"];
	        this.fingerprint = source["fingerprint"];
	        this.user = source["user"];
	        this.address = source["address"];
	        this.teamHost = source["teamHost"];
	    }
	}
	export class ServerExport {
	    path: string;
	    envVars: string[];
	    warnings: string[];
	    compose: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerExport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.envVars = source["envVars"];
	        this.warnings = source["warnings"];
	        this.compose = source["compose"];
	    }
	}
	export class SourceType {
	    id: string;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new SourceType(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	    }
	}
	export class UpdateInfo {
	    current: string;
	    available?: update.Release;
	    installed: boolean;
	    installDir: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.available = this.convertValues(source["available"], update.Release);
	        this.installed = source["installed"];
	        this.installDir = source["installDir"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class WebOpen {
	    mode: string;
	    url: string;
	    title: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new WebOpen(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.url = source["url"];
	        this.title = source["title"];
	        this.reason = source["reason"];
	    }
	}

}

export namespace serversync {
	
	export class StatusProfile {
	    name: string;
	    source: string;
	    created: number;
	    updated: number;
	    unchanged: number;
	    marked: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new StatusProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.source = source["source"];
	        this.created = source["created"];
	        this.updated = source["updated"];
	        this.unchanged = source["unchanged"];
	        this.marked = source["marked"];
	        this.error = source["error"];
	    }
	}

}

export namespace sources {
	
	export class Device {
	    key: string;
	    name: string;
	    ip: string;
	    osHint: string;
	    ports: number[];
	    folder: string;
	    tags: string[];
	    meta: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.ip = source["ip"];
	        this.osHint = source["osHint"];
	        this.ports = source["ports"];
	        this.folder = source["folder"];
	        this.tags = source["tags"];
	        this.meta = source["meta"];
	    }
	}

}

export namespace store {
	
	export class Policy {
	    appLockRequired: boolean;
	    appLockMaxIdleMinutes: number;
	
	    static createFrom(source: any = {}) {
	        return new Policy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.appLockRequired = source["appLockRequired"];
	        this.appLockMaxIdleMinutes = source["appLockMaxIdleMinutes"];
	    }
	}
	export class SourceConfig {
	    host: string;
	    port: number;
	    user: string;
	    password?: string;
	    tokenName: string;
	    tokenValue?: string;
	    verifySsl: boolean;
	    includeOff: boolean;
	    folderFilter: string;
	    nodeFilter: string;
	    filePath: string;
	    delimiter: string;
	    includeRdp: boolean;
	    includeSsh: boolean;
	    includeVnc: boolean;
	    resolveDns: boolean;
	    subnet: string;
	    scanPorts: string;
	    nmapPath: string;
	
	    static createFrom(source: any = {}) {
	        return new SourceConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.tokenName = source["tokenName"];
	        this.tokenValue = source["tokenValue"];
	        this.verifySsl = source["verifySsl"];
	        this.includeOff = source["includeOff"];
	        this.folderFilter = source["folderFilter"];
	        this.nodeFilter = source["nodeFilter"];
	        this.filePath = source["filePath"];
	        this.delimiter = source["delimiter"];
	        this.includeRdp = source["includeRdp"];
	        this.includeSsh = source["includeSsh"];
	        this.includeVnc = source["includeVnc"];
	        this.resolveDns = source["resolveDns"];
	        this.subnet = source["subnet"];
	        this.scanPorts = source["scanPorts"];
	        this.nmapPath = source["nmapPath"];
	    }
	}
	export class Profile {
	    id: string;
	    name: string;
	    sourceType: string;
	    source: SourceConfig;
	    folderMapping: Record<string, string>;
	    defaultFolder: string;
	    credLinux: string;
	    credWindows: string;
	    credByFolder: Record<string, string>;
	    tags: string[];
	    shareRoles: string[];
	    orphanPolicy: string;
	    folderOnCreate: boolean;
	    loginProfile: string;
	    profileByFolder: Record<string, string>;
	    lastRun: string;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.sourceType = source["sourceType"];
	        this.source = this.convertValues(source["source"], SourceConfig);
	        this.folderMapping = source["folderMapping"];
	        this.defaultFolder = source["defaultFolder"];
	        this.credLinux = source["credLinux"];
	        this.credWindows = source["credWindows"];
	        this.credByFolder = source["credByFolder"];
	        this.tags = source["tags"];
	        this.shareRoles = source["shareRoles"];
	        this.orphanPolicy = source["orphanPolicy"];
	        this.folderOnCreate = source["folderOnCreate"];
	        this.loginProfile = source["loginProfile"];
	        this.profileByFolder = source["profileByFolder"];
	        this.lastRun = source["lastRun"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RunRecord {
	    time: string;
	    profile: string;
	    dryRun: boolean;
	    trigger: string;
	    created: number;
	    updated: number;
	    deleted: number;
	    marked: number;
	    shared: number;
	    failed: number;
	    errors: string[];
	    duration: string;
	
	    static createFrom(source: any = {}) {
	        return new RunRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.profile = source["profile"];
	        this.dryRun = source["dryRun"];
	        this.trigger = source["trigger"];
	        this.created = source["created"];
	        this.updated = source["updated"];
	        this.deleted = source["deleted"];
	        this.marked = source["marked"];
	        this.shared = source["shared"];
	        this.failed = source["failed"];
	        this.errors = source["errors"];
	        this.duration = source["duration"];
	    }
	}
	export class Settings {
	    termixUrl: string;
	    apiKey?: string;
	    verifySsl: boolean;
	    sshUser: string;
	    rdpUser: string;
	    rdpDomain: string;
	    credentialName: string;
	    shareRoles: string[];
	    theme: string;
	    sshTerminal: string;
	    rdpFullscreen: boolean;
	    externalSessions: boolean;
	    localStatusCheck: boolean;
	    appLock: boolean;
	    autoLockMinutes: number;
	    updateCheck: boolean;
        importLocal?: boolean;
	    hostSource: string;
	    centralUrl: string;
	    centralPin: string;
	    hostFile: string;
	    exportKey: string;
	    onlyReachable: boolean;
	    tier: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.termixUrl = source["termixUrl"];
	        this.apiKey = source["apiKey"];
	        this.verifySsl = source["verifySsl"];
	        this.sshUser = source["sshUser"];
	        this.rdpUser = source["rdpUser"];
	        this.rdpDomain = source["rdpDomain"];
	        this.credentialName = source["credentialName"];
	        this.shareRoles = source["shareRoles"];
	        this.theme = source["theme"];
	        this.sshTerminal = source["sshTerminal"];
	        this.rdpFullscreen = source["rdpFullscreen"];
	        this.externalSessions = source["externalSessions"];
	        this.localStatusCheck = source["localStatusCheck"];
	        this.appLock = source["appLock"];
	        this.autoLockMinutes = source["autoLockMinutes"];
	        this.updateCheck = source["updateCheck"];
            this.importLocal = source["importLocal"];
	        this.hostSource = source["hostSource"];
	        this.centralUrl = source["centralUrl"];
	        this.centralPin = source["centralPin"];
	        this.hostFile = source["hostFile"];
	        this.exportKey = source["exportKey"];
	        this.onlyReachable = source["onlyReachable"];
	        this.tier = source["tier"];
	    }
	}

}

export namespace termix {
	
	export class FolderRename {
	    old: string;
	    new: string;
	    parent: string;
	    reason: string;
	    failed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FolderRename(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.old = source["old"];
	        this.new = source["new"];
	        this.parent = source["parent"];
	        this.reason = source["reason"];
	        this.failed = source["failed"];
	    }
	}
	export class AuthEdit {
	    mode: string;
	    password: string;
	    clearPassword: boolean;
	    credentialId: number;
	    profile: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthEdit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.password = source["password"];
	        this.clearPassword = source["clearPassword"];
	        this.credentialId = source["credentialId"];
	        this.profile = source["profile"];
	    }
	}
	
	export class Credential {
	    id: number;
	    name: string;
	    username: string;
	
	    static createFrom(source: any = {}) {
	        return new Credential(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.username = source["username"];
	    }
	}
	export class WebEndpoint {
	    id: string;
	    label: string;
	    scheme: string;
	    port: number;
	    path: string;
	    access: string;
	    render: string;
	    bindHost?: string;
	
	    static createFrom(source: any = {}) {
	        return new WebEndpoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.scheme = source["scheme"];
	        this.port = source["port"];
	        this.path = source["path"];
	        this.access = source["access"];
	        this.render = source["render"];
	        this.bindHost = source["bindHost"];
	    }
	}
	export class ProtocolLogin {
	    authType: string;
	    credentialId: number;
	    username: string;
	    hasPassword: boolean;
	    fields: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new ProtocolLogin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authType = source["authType"];
	        this.credentialId = source["credentialId"];
	        this.username = source["username"];
	        this.hasPassword = source["hasPassword"];
	        this.fields = source["fields"];
	    }
	}
	export class Host {
	    id: number;
	    name: string;
	    ip: string;
	    port: number;
	    username: string;
	    folder: string;
	    tags: string[];
	    connectionType: string;
	    authType: string;
	    credentialId: number;
	    notes: string;
	    pin: boolean;
	    enableSsh: boolean;
	    enableRdp: boolean;
	    enableVnc: boolean;
	    enableTelnet: boolean;
	    sshPort: number;
	    rdpPort: number;
	    vncPort: number;
	    telnetPort: number;
	    rdpUser: string;
	    rdpDomain: string;
	    rdpIgnoreCert: boolean;
	    overrideCredentialUsername: boolean;
	    protocolAuth: Record<string, ProtocolLogin>;
	    statusCheckEnabled: boolean;
	    jumpHostIds: number[];
	    webEndpoints: WebEndpoint[];
	
	    static createFrom(source: any = {}) {
	        return new Host(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.folder = source["folder"];
	        this.tags = source["tags"];
	        this.connectionType = source["connectionType"];
	        this.authType = source["authType"];
	        this.credentialId = source["credentialId"];
	        this.notes = source["notes"];
	        this.pin = source["pin"];
	        this.enableSsh = source["enableSsh"];
	        this.enableRdp = source["enableRdp"];
	        this.enableVnc = source["enableVnc"];
	        this.enableTelnet = source["enableTelnet"];
	        this.sshPort = source["sshPort"];
	        this.rdpPort = source["rdpPort"];
	        this.vncPort = source["vncPort"];
	        this.telnetPort = source["telnetPort"];
	        this.rdpUser = source["rdpUser"];
	        this.rdpDomain = source["rdpDomain"];
	        this.rdpIgnoreCert = source["rdpIgnoreCert"];
	        this.overrideCredentialUsername = source["overrideCredentialUsername"];
	        this.protocolAuth = this.convertValues(source["protocolAuth"], ProtocolLogin, true);
	        this.statusCheckEnabled = source["statusCheckEnabled"];
	        this.jumpHostIds = source["jumpHostIds"];
	        this.webEndpoints = this.convertValues(source["webEndpoints"], WebEndpoint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Role {
	    id: number;
	    name: string;
	    displayName: string;
	
	    static createFrom(source: any = {}) {
	        return new Role(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	    }
	}

}

export namespace update {
	
	export class Mirror {
	    source: string;
	    download: string;
	    sha256: string;
	
	    static createFrom(source: any = {}) {
	        return new Mirror(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.download = source["download"];
	        this.sha256 = source["sha256"];
	    }
	}
	export class Release {
	    version: string;
	    notes: string;
	    url: string;
	    download: string;
	    sha256: string;
	    published: string;
	    source: string;
	    mirrors: Mirror[];
	
	    static createFrom(source: any = {}) {
	        return new Release(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.notes = source["notes"];
	        this.url = source["url"];
	        this.download = source["download"];
	        this.sha256 = source["sha256"];
	        this.published = source["published"];
	        this.source = source["source"];
	        this.mirrors = this.convertValues(source["mirrors"], Mirror);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

