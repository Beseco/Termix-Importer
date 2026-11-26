package sources

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/vmware/govmomi/session"
	"github.com/vmware/govmomi/view"
	"github.com/vmware/govmomi/vim25"
	"github.com/vmware/govmomi/vim25/mo"
	"github.com/vmware/govmomi/vim25/soap"

	"termix-explorer/internal/store"
)

func vmwareClient(ctx context.Context, cfg store.SourceConfig) (*vim25.Client, *session.Manager, error) {
	if cfg.Host == "" || cfg.User == "" {
		return nil, nil, fmt.Errorf("vCenter-Host und Benutzer angeben")
	}
	port := cfg.Port
	if port == 0 {
		port = 443
	}
	u, err := soap.ParseURL(fmt.Sprintf("%s:%d", cfg.Host, port))
	if err != nil {
		return nil, nil, err
	}
	sc := soap.NewClient(u, !cfg.VerifySSL)
	sc.DefaultTransport().Proxy = nil // vCenter is internal
	vc, err := vim25.NewClient(ctx, sc)
	if err != nil {
		return nil, nil, fmt.Errorf("vCenter nicht erreichbar: %w", err)
	}
	sm := session.NewManager(vc)
	if err := sm.Login(ctx, url.UserPassword(cfg.User, cfg.Password)); err != nil {
		return nil, nil, fmt.Errorf("vCenter-Anmeldung fehlgeschlagen: %w", err)
	}
	return vc, sm, nil
}

func discoverVMware(ctx context.Context, cfg store.SourceConfig) ([]Device, error) {
	vc, sm, err := vmwareClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer sm.Logout(context.Background()) //nolint:errcheck

	m := view.NewManager(vc)
	folders, err := folderTree(ctx, m, vc)
	if err != nil {
		return nil, err
	}

	v, err := m.CreateContainerView(ctx, vc.ServiceContent.RootFolder, []string{"VirtualMachine"}, true)
	if err != nil {
		return nil, err
	}
	defer v.Destroy(context.Background()) //nolint:errcheck

	var vms []mo.VirtualMachine
	props := []string{"name", "parent", "config.template", "config.uuid", "config.hardware.numCPU",
		"config.hardware.memoryMB", "runtime.powerState", "guest.ipAddress", "guest.guestFullName"}
	if err := v.Retrieve(ctx, []string{"VirtualMachine"}, props, &vms); err != nil {
		return nil, err
	}

	filter := strings.ToLower(strings.TrimSpace(cfg.FolderFilter))
	var out []Device
	for _, vm := range vms {
		if vm.Config != nil && vm.Config.Template {
			continue
		}
		if !cfg.IncludeOff && vm.Runtime.PowerState != "poweredOn" {
			continue
		}
		if vm.Guest == nil || vm.Guest.IpAddress == "" {
			continue
		}
		ip := vm.Guest.IpAddress
		if strings.HasPrefix(ip, "169.254.") || ip == "0.0.0.0" {
			continue
		}
		path := ""
		if vm.Parent != nil {
			path = folders.path(vm.Parent.Value)
		}
		if filter != "" && !strings.Contains(strings.ToLower(path), filter) {
			continue
		}
		key := vm.Name
		meta := map[string]string{"vcenter": cfg.Host, "powerState": string(vm.Runtime.PowerState)}
		if vm.Config != nil {
			if vm.Config.Uuid != "" {
				key = vm.Config.Uuid
			}
			meta["cpu"] = strconv.Itoa(int(vm.Config.Hardware.NumCPU))
			meta["memoryMB"] = strconv.Itoa(int(vm.Config.Hardware.MemoryMB))
		}
		out = append(out, Device{
			Key:    "vmware:" + key,
			Name:   vm.Name,
			IP:     ip,
			OSHint: vm.Guest.GuestFullName,
			Folder: path,
			Meta:   meta,
		})
	}
	return dedupe(out), nil
}

type folderNode struct{ name, parent string }

type folderMap map[string]folderNode

// path builds "A/B/C" from a folder up to (excluding) the datacenter's "vm" folder.
func (f folderMap) path(id string) string {
	var parts []string
	for i := 0; i < 64; i++ {
		n, ok := f[id]
		if !ok || n.name == "vm" || n.name == "Datacenters" {
			break
		}
		parts = append(parts, n.name)
		id = n.parent
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, "/")
}

func folderTree(ctx context.Context, m *view.Manager, vc *vim25.Client) (folderMap, error) {
	v, err := m.CreateContainerView(ctx, vc.ServiceContent.RootFolder, []string{"Folder"}, true)
	if err != nil {
		return nil, err
	}
	defer v.Destroy(context.Background()) //nolint:errcheck
	var fs []mo.Folder
	if err := v.Retrieve(ctx, []string{"Folder"}, []string{"name", "parent"}, &fs); err != nil {
		return nil, err
	}
	out := folderMap{}
	for _, f := range fs {
		parent := ""
		if f.Parent != nil && f.Parent.Type == "Folder" {
			parent = f.Parent.Value
		}
		out[f.Self.Value] = folderNode{name: f.Name, parent: parent}
	}
	return out, nil
}
