package core

import (
	"fmt"
	"slices"
	"strings"

	"pk95patch/internal/hostscript"
	"pk95patch/internal/model"
	"pk95patch/internal/store"
)

// Update blocks keep an update (one version or every version of a package or pattern) from
// being installed – by policies, by hand ("Sicherheitsupdates", "Alle Updates", full-upgrade)
// and by patch plans – until they are released. The host script gets them as PK95_BLOCK and
// holds the blocked packages for the run, so they do not come in as dependencies either.

const kindBlock = "block"

// Blocks lists the active blocks, newest first; expired ones are removed.
func (c *Core) Blocks() []model.Block {
	list, _ := store.List[model.Block](c.St, kindBlock)
	now := c.now().Unix()
	out := []model.Block{}
	for _, b := range list {
		if b.Until > 0 && b.Until <= now {
			if err := c.St.Delete(kindBlock, b.ID); err == nil {
				c.Event("info", blockScopeName(c, b), "Update-Sperre abgelaufen", blockText(b))
			}
			continue
		}
		out = append(out, b)
	}
	slices.Reverse(out)
	return out
}

// blocksFor returns the blocks that apply to a host.
func (c *Core) blocksFor(h model.Host) []model.Block {
	var out []model.Block
	for _, b := range c.Blocks() {
		if b.Scope == model.BlockAll || (b.Scope == model.BlockGroup && b.Target == h.GroupID) || (b.Scope == model.BlockHost && b.Target == h.ID) {
			out = append(out, b)
		}
	}
	return out
}

// blockSpecs: blocks as job parameter.
func blockSpecs(blocks []model.Block) []string {
	var out []string
	for _, b := range blocks {
		out = append(out, b.Spec())
	}
	return out
}

// blockedBy returns the block covering an update (nil when none).
func blockedBy(blocks []model.Block, name, newVersion string) *model.Block {
	for i, b := range blocks {
		if hostscript.BlockMatches(b.Pattern, b.Version, name, newVersion) {
			return &blocks[i]
		}
	}
	return nil
}

// BlockParams adds the host's blocks to manual upgrade parameters; explicitly chosen packages
// that are blocked are refused.
func (c *Core) BlockParams(hostID string, p *model.JobParams) error {
	h, err := c.Host(hostID)
	if err != nil {
		return err
	}
	blocks := c.blocksFor(h)
	p.Block = blockSpecs(blocks)
	if p.Mode == model.ModePackages {
		for _, u := range c.State(hostID).Inv.Upgradable {
			if !slices.Contains(p.Packages, u.Name) {
				continue
			}
			if b := blockedBy(blocks, u.Name, u.New); b != nil {
				return fmt.Errorf("%s %s ist gesperrt (%s) – erst die Sperre aufheben.", u.Name, u.New, blockText(*b))
			}
		}
	}
	return nil
}

// SaveBlock validates and stores a new block.
func (c *Core) SaveBlock(b model.Block, by string) (model.Block, map[string]string, error) {
	errs := map[string]string{}
	b.Pattern = strings.TrimSpace(b.Pattern)
	b.Version = strings.TrimSpace(b.Version)
	if i := strings.Index(b.Version, ":"); i >= 0 {
		b.Version = b.Version[i+1:] // the epoch does not matter
	}
	b.Reason = strings.TrimSpace(b.Reason)
	if !hostscript.ValidName(b.Pattern) {
		errs["pattern"] = "Paketname oder Muster mit *, z. B. php8.4-*."
	}
	if !hostscript.ValidBlockVersion(b.Version) {
		errs["version"] = "Version wie 8.4.24 oder 8.4.24-1+deb12u1 – oder leer für alle Versionen."
	}
	switch b.Scope {
	case model.BlockAll:
		b.Target = ""
	case model.BlockGroup:
		if _, err := c.Group(b.Target); err != nil {
			errs["target"] = "Unbekannte Richtlinie."
		}
	case model.BlockHost:
		if _, err := c.Host(b.Target); err != nil {
			errs["target"] = "Unbekannter Client."
		}
	default:
		errs["scope"] = "Bitte wählen, wofür die Sperre gilt."
	}
	if len([]rune(b.Reason)) > 200 {
		errs["reason"] = "Höchstens 200 Zeichen."
	}
	if b.Until != 0 && b.Until <= c.now().Unix() {
		errs["until"] = "Das Datum liegt in der Vergangenheit."
	}
	if len(errs) > 0 {
		return b, errs, nil
	}
	b.ID, b.Created, b.By = NewID(), c.now().Unix(), by
	if err := c.St.Put(kindBlock, b.ID, b); err != nil {
		return b, nil, err
	}
	c.Event("info", blockScopeName(c, b), "Update gesperrt", blockText(b)+" – von "+by)
	return b, nil, nil
}

// ReleaseBlock removes a block.
func (c *Core) ReleaseBlock(id, by string) error {
	var b model.Block
	if err := c.St.Get(kindBlock, id, &b); err != nil {
		return err
	}
	if err := c.St.Delete(kindBlock, id); err != nil {
		return err
	}
	c.Event("info", blockScopeName(c, b), "Update-Sperre aufgehoben", blockText(b)+" – von "+by)
	return nil
}

// blockText: "php8.4-* 8.4.24 – Grund".
func blockText(b model.Block) string {
	s := b.Pattern
	if b.Version != "" {
		s += " " + b.Version
	} else {
		s += " (alle Versionen)"
	}
	if b.Reason != "" {
		s += " – " + b.Reason
	}
	return s
}

// blockScopeName names what a block applies to (event source, UI).
func blockScopeName(c *Core, b model.Block) string {
	switch b.Scope {
	case model.BlockGroup:
		if g, err := c.Group(b.Target); err == nil {
			return "Richtlinie " + g.Name
		}
		return "Gelöschte Richtlinie"
	case model.BlockHost:
		if h, err := c.Host(b.Target); err == nil {
			return h.Name
		}
		return "Gelöschter Client"
	}
	return "Alle Clients"
}

// BlockView is a block with the updates it currently holds back.
type BlockView struct {
	model.Block
	ScopeName string   `json:"scope_name"`
	Holds     []string `json:"holds"` // "host: package version"
}

// BlockViews lists the blocks with the updates they hold back right now.
func (c *Core) BlockViews() []BlockView {
	hosts := c.Hosts()
	out := []BlockView{}
	for _, b := range c.Blocks() {
		v := BlockView{Block: b, ScopeName: blockScopeName(c, b), Holds: []string{}}
		for _, h := range hosts {
			if b.Scope == model.BlockGroup && h.GroupID != b.Target || b.Scope == model.BlockHost && h.ID != b.Target {
				continue
			}
			for _, u := range c.State(h.ID).Inv.Upgradable {
				if hostscript.BlockMatches(b.Pattern, b.Version, u.Name, u.New) {
					v.Holds = append(v.Holds, h.Name+": "+u.Name+" "+u.New)
				}
			}
		}
		out = append(out, v)
	}
	return out
}

// BlockRef points from a blocked update to its block (HostDetail.Blocked), or from an installed
// one to the blocks that keep it from other clients.
type BlockRef struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Until int64  `json:"until,omitempty"`
	// Scope and ScopeName (installed updates only): the widest block, and what all of them cover.
	Scope     string `json:"scope,omitempty"`
	ScopeName string `json:"scope_name,omitempty"`
}

// InstalledBlock tells whether the version of a package that is installed somewhere is blocked, for
// whichever clients. A block for all clients wins; else the names of all scopes are listed.
func (c *Core) InstalledBlock(blocks []model.Block, name, version string) *BlockRef {
	var ref *BlockRef
	var scopes []string
	for _, b := range blocks {
		if !hostscript.BlockMatches(b.Pattern, b.Version, name, version) {
			continue
		}
		r := &BlockRef{ID: b.ID, Text: blockText(b), Until: b.Until, Scope: b.Scope, ScopeName: blockScopeName(c, b)}
		if b.Scope == model.BlockAll {
			return r
		}
		if ref == nil || ref.Scope == model.BlockHost && b.Scope == model.BlockGroup {
			ref = r
		}
		if !slices.Contains(scopes, r.ScopeName) {
			scopes = append(scopes, r.ScopeName)
		}
	}
	if ref != nil {
		ref.ScopeName = strings.Join(scopes, ", ")
	}
	return ref
}

// JobView is a job for the UI: with what blocking its installed packages needs.
type JobView struct {
	model.Job
	Windows bool                `json:"windows,omitempty"`
	Blocked map[string]BlockRef `json:"blocked,omitempty"` // package name → block of the installed version
}

// JobView loads a job with the blocks of the packages it installed.
func (c *Core) JobView(id int64) (JobView, error) {
	j, err := c.St.Job(id)
	v := JobView{Job: j}
	if err != nil || len(j.Changes) == 0 || j.Kind != model.JobUpgrade && j.Kind != model.JobRelease {
		return v, err
	}
	v.Windows = c.State(j.HostID).Inv.OS.ID == "windows"
	blocks := c.Blocks()
	for _, ch := range j.Changes {
		if b := c.InstalledBlock(blocks, ch.Name, ch.To); b != nil && ch.To != "" {
			if v.Blocked == nil {
				v.Blocked = map[string]BlockRef{}
			}
			v.Blocked[ch.Name] = *b
		}
	}
	return v, nil
}

// currentBlocks gives an upgrade job the blocks of this moment when it is handed out: it may have
// waited since before somebody blocked (or released) an update.
func (c *Core) currentBlocks(h model.Host, j *model.Job) {
	if j.Kind == model.JobUpgrade {
		j.Params.Block = blockSpecs(c.blocksFor(h))
	}
}

// blockedUpdates maps the blocked updates of a host to their block.
func (c *Core) blockedUpdates(h model.Host, st HostState) map[string]BlockRef {
	out := map[string]BlockRef{}
	blocks := c.blocksFor(h)
	for _, u := range st.Inv.Upgradable {
		if b := blockedBy(blocks, u.Name, u.New); b != nil {
			out[u.Name] = BlockRef{ID: b.ID, Text: blockText(*b), Until: b.Until}
		}
	}
	return out
}
