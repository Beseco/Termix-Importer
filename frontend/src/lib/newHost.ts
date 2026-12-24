import {Host, termix} from '../api'

export const DEFAULT_PORT: Record<string, number> = {ssh: 22, rdp: 3389, vnc: 5900, telnet: 23}

/** An empty host for "Neuer Host" (id 0 = not yet in Termix). */
export function newHost(folder = ''): Host {
    return termix.Host.createFrom({
        id: 0, name: '', ip: '', port: DEFAULT_PORT.ssh, username: '', folder, tags: [], connectionType: 'ssh',
        authType: 'none', credentialId: 0, notes: '', pin: false,
        enableSsh: true, enableRdp: false, enableVnc: false, enableTelnet: false,
        sshPort: 0, rdpPort: 0, vncPort: 0, telnetPort: 0, rdpUser: '', rdpDomain: '', rdpIgnoreCert: false,
        overrideCredentialUsername: false, protocolAuth: {}, statusCheckEnabled: true, jumpHostIds: [], webEndpoints: [],
    })
}
