package herdr

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// The UI has one short wait budget regardless of machine count. Each
// machine has its own bounded workers and can finish after the caller
// leaves. A write always revalidates the target via Core.Input.
const coreRefreshLimit = 3 * time.Second
const coreFirstPaint = 90 * time.Millisecond

type coreInventory struct {
	updated   time.Time
	ready     chan struct{}
	addresses []string
}
type coreMachineView struct {
	addresses []string
	ready     chan struct{}
	rows      map[string]PaneSummary
	updated   time.Time
}

func machineOf(addr string) string {
	if name, _, ok := strings.Cut(addr, "/"); ok {
		return name
	}
	return "local"
}

func (c *Core) list() *coreInventory {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inventory != nil {
		return c.inventory
	}
	inv := &coreInventory{ready: make(chan struct{})}
	c.inventory = inv
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), coreRefreshLimit)
		defer cancel()
		raw, err := c.run(ctx, "ls", "--json")
		var list struct {
			Terminals []struct{ Address, State string }
		}
		if err == nil && json.Unmarshal(raw, &list) == nil {
			seen := map[string]bool{}
			for _, t := range list.Terminals {
				if t.State != "live" || !c.allowed(t.Address) || seen[t.Address] {
					continue
				}
				seen[t.Address] = true
				inv.addresses = append(inv.addresses, t.Address)
			}
		}
		c.mu.Lock()
		inv.updated = time.Now()
		c.lastList = inv
		close(inv.ready)
		c.mu.Unlock()
	}()
	return inv
}

func (c *Core) refreshMachine(machine string, addresses []string) *coreMachineView {
	old := c.snapshots[machine]
	if old != nil && old.ready != nil {
		return old
	}
	view := &coreMachineView{addresses: addresses, ready: make(chan struct{})}
	if old != nil && slices.Equal(old.addresses, addresses) {
		view.rows = old.rows
		view.updated = old.updated
	}
	c.snapshots[machine] = view
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), coreRefreshLimit)
		defer cancel()
		jobs := make([]PaneSummary, len(addresses))
		for i, a := range addresses {
			jobs[i].PaneID = a
		}
		panes := observeBatch(jobs, func(p PaneSummary) PaneSummary { return c.observe(ctx, p.PaneID) })
		rows := make(map[string]PaneSummary, len(panes))
		for i, p := range panes {
			if p.PaneID != "" {
				rows[addresses[i]] = p
			}
		}
		c.mu.Lock()
		view.rows = rows
		view.updated = time.Now()
		close(view.ready)
		view.ready = nil
		c.mu.Unlock()
	}()
	return view
}

func (c *Core) snapshot(preferred string) []PaneSummary {
	ctx, cancel := context.WithTimeout(context.Background(), coreFirstPaint)
	defer cancel()
	inv := c.list()
	select {
	case <-inv.ready:
	case <-ctx.Done():
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.lastList == nil || time.Since(c.lastList.updated) >= coreRefreshLimit {
			return nil
		}
		return c.rowsLocked(c.lastList)
	}
	groups := map[string][]string{}
	for _, addr := range inv.addresses {
		machine := machineOf(addr)
		groups[machine] = append(groups[machine], addr)
	}
	c.mu.Lock()
	if c.inventory == inv {
		c.inventory = nil
	}
	if inv != c.lastList || time.Since(inv.updated) >= coreRefreshLimit {
		c.mu.Unlock()
		return nil
	}
	if c.snapshots == nil {
		c.snapshots = map[string]*coreMachineView{}
	}
	for machine, view := range c.snapshots {
		if len(groups[machine]) == 0 && view.ready == nil {
			delete(c.snapshots, machine)
		}
	}
	var wait []chan struct{}
	parts := strings.Split(preferred, ":")
	for machine, addresses := range groups {
		view := c.refreshMachine(machine, addresses)
		if (preferred == "" && (machine == "local" || view.updated.IsZero())) || (len(parts) == 4 && parts[0] == "core" && machineOf(parts[1]) == machine) {
			wait = append(wait, view.ready)
		}
	}
	c.mu.Unlock()
	for _, ready := range wait {
		select {
		case <-ready:
		case <-ctx.Done():
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rowsLocked(inv)
}

func (c *Core) rowsLocked(inv *coreInventory) []PaneSummary {
	var result []PaneSummary
	for _, addr := range inv.addresses {
		view := c.snapshots[machineOf(addr)]
		if view != nil && time.Since(view.updated) < coreRefreshLimit {
			if p, ok := view.rows[addr]; ok {
				result = append(result, p)
			}
		}
	}
	return result
}
