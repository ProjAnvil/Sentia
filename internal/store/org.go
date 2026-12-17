// org.go: the org-structure tree (org-chart spec 2026-11-20) — OrgNode CRUD with
// cycle/depth/RDN-name guards, UserOrgNode membership edges with the multi-identity
// cap, and the tree assembly for GET /api/org/tree. Strictly orthogonal to the RBAC
// groups_/user_groups tables in auth.go: nothing here feeds GroupsOf or role_matrix.
package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"sentia/internal/model"

	"gorm.io/gorm"
)

// OrgMaxIdentities caps how many nodes one user may attach to — an anti-fat-finger
// guard for drag-drop batches, not a business limit (matrix orgs remain legal up to it).
// Exported: the ORG_MEMBERSHIP_LIMIT errcode template interpolates it.
const OrgMaxIdentities = 10

// orgMembersEmbedCap bounds the members embedded per node in GET /api/org/tree
// ?with_members=1; beyond it the node reports members_truncated and the frontend
// lazy-loads via GET /api/org/nodes/:id/members.
const orgMembersEmbedCap = 50

// Sentinel errors mapped onto the ORG_ errcode family in org_handlers.go.
var (
	ErrOrgCycle           = errors.New("org move creates a cycle")
	ErrOrgDepth           = fmt.Errorf("org tree depth exceeds %d levels", model.OrgMaxDepth)
	ErrOrgDupName         = errors.New("org sibling name exists")
	ErrOrgHasChildren     = errors.New("org node has child nodes")
	ErrOrgAttachment      = errors.New("org membership row required")
	ErrOrgMembershipLimit = fmt.Errorf("user already holds %d org identities", OrgMaxIdentities)
)

// OrgMember is one membership edge joined onto the user (tree embed + node member list).
// NodeID rides along for the grouped embed scan only (never serialized — the embed
// nests members under their node already).
type OrgMember struct {
	NodeID int64  `json:"-"`
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	IsLead bool   `json:"is_lead"`
}

// OrgTreeNode assembles the GET /api/org/tree payload: the node, membership counts
// (always), the embedded members (opt-in, capped) and children ordered by (sort, id).
type OrgTreeNode struct {
	model.OrgNode
	MemberCount      int            `json:"member_count"`
	LeadCount        int            `json:"lead_count"`
	Members          []OrgMember    `json:"members,omitempty"`
	MembersTruncated bool           `json:"members_truncated,omitempty"`
	Children         []*OrgTreeNode `json:"children"`
}

// ---------- reads ----------

// OrgTree assembles the whole tree. withMembers embeds per-node membership lists
// (leads first, then name; capped at orgMembersEmbedCap with MembersTruncated set);
// member/lead counts are always present so the count-only default stays O(nodes).
func (s *Store) OrgTree(withMembers bool) ([]*OrgTreeNode, error) {
	var nodes []model.OrgNode
	if err := s.db.Order("sort, id").Find(&nodes).Error; err != nil {
		return nil, err
	}
	byID := make(map[int64]*OrgTreeNode, len(nodes))
	roots := []*OrgTreeNode{}
	for i := range nodes {
		byID[nodes[i].ID] = &OrgTreeNode{OrgNode: nodes[i], Children: []*OrgTreeNode{}}
	}
	type cnt struct {
		NodeID int64
		Member int
		Lead   int
	}
	var counts []cnt
	if err := s.db.Table("sys_org_members").
		Select("node_id, COUNT(*) AS member, SUM(CASE WHEN is_lead THEN 1 ELSE 0 END) AS lead").
		Group("node_id").Scan(&counts).Error; err != nil {
		return nil, err
	}
	for _, c := range counts {
		if n, ok := byID[c.NodeID]; ok {
			n.MemberCount, n.LeadCount = c.Member, c.Lead
		}
	}
	if withMembers {
		var ms []OrgMember
		if err := s.db.Table("sys_org_members uon").
			Select("uon.node_id, uon.user_id, uon.is_lead, u.name, u.email").
			Joins("JOIN sys_auth_users u ON u.id = uon.user_id").
			Order("uon.node_id, uon.is_lead DESC, u.name").Scan(&ms).Error; err != nil {
			return nil, err
		}
		perNode := map[int64][]OrgMember{}
		for _, m := range ms {
			perNode[m.NodeID] = append(perNode[m.NodeID], m)
		}
		for id, list := range perNode {
			n := byID[id]
			if n == nil {
				continue // membership on a deleted node cannot happen (cascade), skip defensively
			}
			if len(list) > orgMembersEmbedCap {
				n.Members = list[:orgMembersEmbedCap]
				n.MembersTruncated = true
			} else {
				n.Members = list
			}
		}
	}
	// Link children (the ORDER BY above already sorted each sibling list by sort, id).
	for i := range nodes {
		n := byID[nodes[i].ID]
		if nodes[i].ParentID == 0 {
			roots = append(roots, n)
		} else if p, ok := byID[nodes[i].ParentID]; ok {
			p.Children = append(p.Children, n)
		} else {
			// Orphan: deletes guard children so this needs a manual DB edit;
			// promote to root rather than silently drop the subtree.
			roots = append(roots, n)
		}
	}
	return roots, nil
}

// OrgNodeMembers pages one node's member list (leads first, then name).
func (s *Store) OrgNodeMembers(nodeID int64, limit, offset int) ([]OrgMember, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := s.db.Table("sys_org_members").Where("node_id = ?", nodeID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []OrgMember{}
	err := s.db.Table("sys_org_members uon").
		Select("uon.node_id, uon.user_id, uon.is_lead, u.name, u.email").
		Joins("JOIN sys_auth_users u ON u.id = uon.user_id").
		Where("uon.node_id = ?", nodeID).
		Order("uon.is_lead DESC, u.name").
		Limit(limit).Offset(offset).Scan(&out).Error
	return out, total, err
}

// ---------- node CRUD ----------

func (s *Store) orgNodeExists(id int64) (bool, error) {
	if id == 0 {
		return true, nil // root sentinel: parent_id 0 is always a valid parent
	}
	var n model.OrgNode
	err := s.db.Select("id").Where("id = ?", id).First(&n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

// orgSiblingNameFree enforces RDN semantics: (parent, name) unique, excluding the
// node itself on renames (excludeID 0 = create).
func (s *Store) orgSiblingNameFree(parentID, excludeID int64, name string) (bool, error) {
	var n model.OrgNode
	q := s.db.Select("id").Where("parent_id = ? AND name = ?", parentID, name)
	if excludeID != 0 {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.First(&n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, nil
	}
	return false, err
}

// orgAncestorDepth walks the parent chain from id to the root and returns the number
// of steps (a root = 0). The ErrOrgDepth guard makes the walk cycle-safe even if a
// manual DB edit ever introduced a loop.
func (s *Store) orgAncestorDepth(id int64) (int, error) {
	depth := 0
	for cur := id; cur != 0; depth++ {
		if depth > model.OrgMaxDepth {
			return 0, ErrOrgDepth
		}
		var parent int64
		if err := s.db.Model(&model.OrgNode{}).Select("parent_id").Where("id = ?", cur).Scan(&parent).Error; err != nil {
			return 0, err
		}
		if parent == 0 {
			break
		}
		cur = parent
	}
	return depth, nil
}

// orgSubtreeHeight returns the subtree height rooted at id (a leaf = 1).
func (s *Store) orgSubtreeHeight(id int64) (int, error) {
	var children []int64
	if err := s.db.Model(&model.OrgNode{}).Where("parent_id = ?", id).Pluck("id", &children).Error; err != nil {
		return 0, err
	}
	best := 1
	for _, ch := range children {
		h, err := s.orgSubtreeHeight(ch)
		if err != nil {
			return 0, err
		}
		if h+1 > best {
			best = h + 1
		}
	}
	return best, nil
}

// orgParentChainHas reports whether target appears on id's ancestor chain (moving
// target under id would then create a cycle; id == target counts).
func (s *Store) orgParentChainHas(id, target int64) (bool, error) {
	for cur := id; cur != 0; {
		if cur == target {
			return true, nil
		}
		var parent int64
		if err := s.db.Model(&model.OrgNode{}).Select("parent_id").Where("id = ?", cur).Scan(&parent).Error; err != nil {
			return false, err
		}
		if parent == 0 {
			break
		}
		cur = parent
	}
	return false, nil
}

// OrgNodeCreate validates and inserts a node. Depth rule: ancestor chain of the
// parent + 1 (the new node) + 0 must stay within OrgMaxDepth.
func (s *Store) OrgNodeCreate(name string, parentID int64, typ string, sort int) (*model.OrgNode, error) {
	if typ != model.OrgNodeTypeDepartment && typ != model.OrgNodeTypeGroup {
		return nil, fmt.Errorf("invalid org node type %q", typ)
	}
	if exists, err := s.orgNodeExists(parentID); err != nil {
		return nil, err
	} else if !exists {
		return nil, gorm.ErrRecordNotFound
	}
	pDepth, err := s.orgAncestorDepth(parentID)
	if err != nil {
		return nil, err
	}
	if pDepth+1+1 > model.OrgMaxDepth {
		return nil, ErrOrgDepth
	}
	if free, err := s.orgSiblingNameFree(parentID, 0, name); err != nil {
		return nil, err
	} else if !free {
		return nil, ErrOrgDupName
	}
	n := model.OrgNode{Name: name, ParentID: parentID, Type: typ, Sort: sort}
	if err := s.db.Create(&n).Error; err != nil {
		return nil, err
	}
	return &n, nil
}

// OrgNodeUpdate renames and/or moves a node. name/parentID/sort are pointers so the
// caller distinguishes "absent" from zero; move checks cycle (own descendant), depth
// (ancestor chain + subtree height) and RDN uniqueness in the target sibling set.
func (s *Store) OrgNodeUpdate(id int64, name *string, parentID *int64, sort *int) (*model.OrgNode, error) {
	var n model.OrgNode
	if err := s.db.First(&n, id).Error; err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if name != nil && *name != n.Name {
		free, err := s.orgSiblingNameFree(n.ParentID, id, *name)
		if err != nil {
			return nil, err
		}
		if !free {
			return nil, ErrOrgDupName
		}
		updates["name"] = *name
	}
	if sort != nil {
		updates["sort"] = *sort
	}
	if parentID != nil && *parentID != n.ParentID {
		target := *parentID
		if target == id {
			return nil, ErrOrgCycle
		}
		if exists, err := s.orgNodeExists(target); err != nil {
			return nil, err
		} else if !exists {
			return nil, gorm.ErrRecordNotFound
		}
		if has, err := s.orgParentChainHas(target, id); err != nil {
			return nil, err
		} else if has {
			return nil, ErrOrgCycle
		}
		aDepth, err := s.orgAncestorDepth(target)
		if err != nil {
			return nil, err
		}
		hHeight, err := s.orgSubtreeHeight(id)
		if err != nil {
			return nil, err
		}
		if aDepth+1+hHeight > model.OrgMaxDepth {
			return nil, ErrOrgDepth
		}
		// Rename+move in one request: the RDN check in the target sibling set must
		// use the incoming name, not the pre-rename one.
		finalName := n.Name
		if name != nil {
			finalName = *name
		}
		free, err := s.orgSiblingNameFree(target, id, finalName)
		if err != nil {
			return nil, err
		}
		if !free {
			return nil, ErrOrgDupName
		}
		updates["parent_id"] = target
	}
	if len(updates) == 0 {
		return &n, nil
	}
	if err := s.db.Model(&n).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := s.db.First(&n, id).Error; err != nil {
		return nil, err
	}
	return &n, nil
}

// OrgNodeDelete removes a childless node and cascades its membership edges (users
// themselves are never touched; the audit log is the only trace, matching the
// UserGroup delete precedent).
func (s *Store) OrgNodeDelete(id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var children int64
		if err := tx.Model(&model.OrgNode{}).Where("parent_id = ?", id).Count(&children).Error; err != nil {
			return err
		}
		if children > 0 {
			return ErrOrgHasChildren
		}
		res := tx.Where("node_id = ?", id).Delete(&model.UserOrgNode{})
		if res.Error != nil {
			return res.Error
		}
		return tx.Delete(&model.OrgNode{}, id).Error
	})
}

// ---------- membership ----------

// OrgAttach upserts the (user, node) edge. Existing edges keep their lead flag
// (re-dropping a member on the same node is idempotent); new edges honour the
// body's is_lead. The identity guard counts distinct nodes per user.
func (s *Store) OrgAttach(userID, nodeID int64, isLead bool) error {
	exists, err := s.orgNodeExists(nodeID)
	if err != nil {
		return err
	}
	if !exists {
		return gorm.ErrRecordNotFound
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.UserOrgNode{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		var edge model.UserOrgNode
		err := tx.Where("user_id = ? AND node_id = ?", userID, nodeID).First(&edge).Error
		switch {
		case err == nil:
			return nil // already attached — idempotent no-op keeps the existing lead flag
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		if count >= OrgMaxIdentities {
			return ErrOrgMembershipLimit
		}
		return tx.Create(&model.UserOrgNode{UserID: userID, NodeID: nodeID, IsLead: isLead}).Error
	})
}

// OrgDetach removes the edge (and its lead flag with it).
func (s *Store) OrgDetach(userID, nodeID int64) error {
	return s.db.Where("user_id = ? AND node_id = ?", userID, nodeID).Delete(&model.UserOrgNode{}).Error
}

// OrgSetLead toggles the lead flag on an existing edge only.
func (s *Store) OrgSetLead(userID, nodeID int64, isLead bool) error {
	res := s.db.Model(&model.UserOrgNode{}).
		Where("user_id = ? AND node_id = ?", userID, nodeID).
		Update("is_lead", isLead)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrOrgAttachment
	}
	return nil
}

// ---------- one-time seed ----------

// orgSeedNames: builtin role key -> seeded top-level node name (DB English
// baseline; org node names are admin-curated data with no translation layer).
var orgSeedNames = map[string]string{
	"product": "Product", "development": "Development", "testing": "Testing",
	"operations": "Operations", "architect": "Architect", "project_admin": "Project Admin",
}

// DepartmentGateRole reports whether a department node the user belongs to
// owns the given gate role. Department nodes participate in gate routing
// (conformance spec D2); group nodes never do.
func (s *Store) DepartmentGateRole(userID int64, role string) bool {
	if role == "" {
		return false
	}
	var n int64
	s.db.Table(model.TableSysOrgMembers+" AS m").
		Joins("JOIN "+model.TableSysOrgNodes+" n ON n.id = m.node_id").
		Where("m.user_id = ? AND n.type = ? AND n.gate_role = ?", userID, model.OrgNodeTypeDepartment, role).
		Count(&n)
	return n > 0
}

// DepartmentProjectIDs returns the department-scope project ids of a user.
func (s *Store) DepartmentProjectIDs(userID int64) []int64 {
	var rows []string
	s.db.Table(model.TableSysOrgMembers+" AS m").
		Joins("JOIN "+model.TableSysOrgNodes+" n ON n.id = m.node_id").
		Where("m.user_id = ? AND n.type = ? AND n.project_ids <> ''", userID, model.OrgNodeTypeDepartment).
		Pluck("n.project_ids", &rows)
	out := []int64{}
	seen := map[int64]bool{}
	for _, row := range rows {
		for _, part := range strings.Split(row, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err == nil && id > 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// seedOrgFromGroups is the one-time org-tree backfill driven from Seed(): one
// top-level node per builtin role group (type=group) plus a copy of user_groups
// as initial is_lead=false memberships. FirstOrCreate everywhere + the
// org.seed.backfill idempotency key in Seed keep re-runs inert; admin edits made
// between runs are never overwritten.
func (s *Store) seedOrgFromGroups() error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		keyToNode := map[string]int64{}
		for i, key := range model.BuiltinGroups {
			name := orgSeedNames[key]
			if name == "" {
				name = key
			}
			n := model.OrgNode{ParentID: 0, Name: name, Type: model.OrgNodeTypeGroup, Sort: i + 1}
			if err := tx.Where(model.OrgNode{ParentID: 0, Name: name}).FirstOrCreate(&n).Error; err != nil {
				return err
			}
			keyToNode[key] = n.ID
		}
		var groups []model.Group
		if err := tx.Find(&groups).Error; err != nil {
			return err
		}
		idToKey := map[int64]string{}
		for _, g := range groups {
			idToKey[g.ID] = g.Name
		}
		var rows []struct {
			UserID  int64
			GroupID int64
		}
		if err := tx.Table("sys_rbac_user_groups").Select("user_id, group_id").Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			nodeID := keyToNode[idToKey[r.GroupID]]
			if nodeID == 0 {
				continue // custom group created after this map was built — admin attaches by hand
			}
			edge := model.UserOrgNode{UserID: r.UserID, NodeID: nodeID}
			if err := tx.Where(&edge).FirstOrCreate(&edge).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
