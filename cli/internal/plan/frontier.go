package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

type Client interface {
	Issue(iid int) (Issue, error)
	MergeRequests(iid int) ([]MergeRequest, error)
	MergeRequest(iid int) (MergeRequest, error)
	FindRootMRs(source, target string, projectID int) ([]MergeRequest, error)
	ProjectInfo() (Project, error)
	IsAncestor(sha, descendant string) (bool, error)
	FirstParent(sha string) (string, error)
	CommitBranches(sha string) (map[string]struct{}, error)
}

type GLabClient struct {
	project string
	bin     string
	dir     string
}

func NewGLabClient(project string, repoRoot ...string) *GLabClient {
	encoded := ":id"
	if project != "" {
		encoded = pyURLQuote(project)
	}
	client := &GLabClient{project: encoded, bin: "glab"}
	if len(repoRoot) > 0 {
		client.dir = repoRoot[0]
	}
	return client
}

func (c *GLabClient) run(args ...string) ([]byte, error) {
	bin := c.bin
	cmd := exec.Command(bin, args...)
	cmd.Dir = c.dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("command %v failed: %w (%s)", append([]string{bin}, args...), err, msg)
		}
		return nil, fmt.Errorf("command %v failed: %w", append([]string{bin}, args...), err)
	}
	return stdout.Bytes(), nil
}

func (c *GLabClient) endpoint(suffix string) string {
	if suffix == "" {
		return "projects/" + c.project
	}
	return "projects/" + c.project + "/" + suffix
}

func (c *GLabClient) getJSON(suffix string, out any) error {
	raw, err := c.run("api", c.endpoint(suffix))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode glab response for %s: %w", suffix, err)
	}
	return nil
}

func decodePages[T any](raw []byte) ([]T, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var out []T
	pages := 0
	for {
		var page []T
		err := dec.Decode(&page)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if page == nil {
			return nil, errors.New("glab paginated response page must be a JSON array, got null")
		}
		pages++
		out = append(out, page...)
	}
	if pages == 0 {
		return nil, errors.New("glab paginated response contained no JSON pages")
	}
	return out, nil
}

func (c *GLabClient) Issue(iid int) (Issue, error) {
	var out Issue
	err := c.getJSON(fmt.Sprintf("issues/%d", iid), &out)
	return out, err
}

func (c *GLabClient) MergeRequests(iid int) ([]MergeRequest, error) {
	raw, err := c.run("api", "--paginate", c.endpoint(fmt.Sprintf("issues/%d/related_merge_requests?per_page=100", iid)))
	if err != nil {
		return nil, err
	}
	return decodePages[MergeRequest](raw)
}

func (c *GLabClient) MergeRequest(iid int) (MergeRequest, error) {
	var out MergeRequest
	err := c.getJSON(fmt.Sprintf("merge_requests/%d", iid), &out)
	return out, err
}

func (c *GLabClient) FindRootMRs(source, target string, projectID int) ([]MergeRequest, error) {
	query := fmt.Sprintf("source_branch=%s&target_branch=%s&per_page=100", pyURLQuote(source), pyURLQuote(target))
	raw, err := c.run("api", "--paginate", c.endpoint("merge_requests?"+query))
	if err != nil {
		return nil, err
	}
	all, err := decodePages[MergeRequest](raw)
	if err != nil {
		return nil, err
	}
	var out []MergeRequest
	for _, mr := range all {
		if SameProject(mr, projectID) && mr.SourceBranch == source && mr.TargetBranch == target {
			out = append(out, mr)
		}
	}
	return out, nil
}

func (c *GLabClient) ProjectInfo() (Project, error) {
	var out Project
	if err := c.getJSON("", &out); err != nil {
		return Project{}, err
	}
	if out.ID == 0 || strings.TrimSpace(out.DefaultBranch) == "" {
		return Project{}, errors.New("glab project response must include a non-zero id and default_branch")
	}
	return out, nil
}

func (c *GLabClient) IsAncestor(sha, descendant string) (bool, error) {
	query := fmt.Sprintf("refs%%5B%%5D=%s&refs%%5B%%5D=%s", pyURLQuote(sha), pyURLQuote(descendant))
	var resp struct {
		ID string `json:"id"`
	}
	if err := c.getJSON("repository/merge_base?"+query, &resp); err != nil {
		return false, err
	}
	return resp.ID == sha, nil
}

func (c *GLabClient) FirstParent(sha string) (string, error) {
	var resp struct {
		ParentIDs []string `json:"parent_ids"`
	}
	if err := c.getJSON("repository/commits/"+pyURLQuote(sha), &resp); err != nil {
		return "", err
	}
	if len(resp.ParentIDs) > 1 {
		return resp.ParentIDs[0], nil
	}
	return "", nil
}

func (c *GLabClient) CommitBranches(sha string) (map[string]struct{}, error) {
	raw, err := c.run("api", "--paginate", c.endpoint(fmt.Sprintf("repository/commits/%s/refs?type=branch&per_page=100", pyURLQuote(sha))))
	if err != nil {
		return nil, err
	}
	type refItem struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	items, err := decodePages[refItem](raw)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item.Type == "branch" {
			out[item.Name] = struct{}{}
		}
	}
	return out, nil
}

func SameProject(mr MergeRequest, projectID int) bool {
	return projectID != 0 && mr.SourceProjectID == projectID && mr.TargetProjectID == projectID
}

func PreservedMerge(client Client, mr MergeRequest) (string, error) {
	head := mr.SHA
	landed := mr.MergeCommitSHA
	if landed == "" && mr.CommitSHA == head {
		landed = head
	}
	if head == "" || landed == "" || mr.SquashCommitSHA != "" {
		return "", nil
	}
	if head != landed {
		ok, err := client.IsAncestor(head, landed)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", nil
		}
	}
	return landed, nil
}

func IsInvalidMergedReason(reason string) bool {
	return strings.Contains(reason, MergedMissingEvidence) ||
		strings.Contains(reason, MergedUnreachable) ||
		strings.Contains(reason, MergedWrongTarget)
}

func mrMatchesUnit(description, identity string) bool {
	re := regexp.MustCompile(`(?im)^` + pyre.SpaceClass + `*(?:[-*]` + pyre.SpaceClass + `*)?Unit:` + pyre.SpaceClass + `*` + "`?" + regexp.QuoteMeta(identity))
	offset := 0
	for offset < len(description) {
		loc := re.FindStringIndex(description[offset:])
		if loc == nil {
			return false
		}
		end := offset + loc[1]
		if end >= len(description) {
			return true
		}
		r, _ := utf8.DecodeRuneInString(description[end:])
		if !pyre.IsWord(r) && r != '-' {
			return true
		}
		_, sz := utf8.DecodeRuneInString(description[offset+loc[0]:])
		offset = offset + loc[0] + max(sz, 1)
	}
	return false
}

func isActiveMRState(state string) bool {
	return state == "opened" || state == "locked" || state == "merged"
}

func CurrentStates(client Client, units []Unit, target string, carrier *Carrier, rootMR *MergeRequest, projectID int, planIssue Issue, statusLabels map[string][]string) ([]UnitState, error) {
	base := make(map[string]UnitState, len(units))
	order := make([]string, 0, len(units))
	tracked := make(map[int]struct{})

	for _, unit := range units {
		iid := unit.ChildIID
		if iid == 0 {
			iid = planIssue.IID
		}
		issue := planIssue
		if unit.ChildIID != 0 {
			var err error
			issue, err = client.Issue(unit.ChildIID)
			if err != nil {
				return nil, err
			}
		}
		labels := make(map[string]struct{}, len(issue.Labels))
		for _, l := range issue.Labels {
			labels[l] = struct{}{}
		}

		var mrs []MergeRequest
		if unit.MRIID != 0 {
			mr, err := client.MergeRequest(unit.MRIID)
			if err != nil {
				return nil, err
			}
			mrs = []MergeRequest{mr}
		} else if iid != 0 {
			related, err := client.MergeRequests(iid)
			if err != nil {
				return nil, err
			}
			for _, mr := range related {
				if mrMatchesUnit(mr.Description, unit.Identity) {
					mrs = append(mrs, mr)
				}
			}
		}

		if carrier != nil {
			var active []MergeRequest
			for _, mr := range mrs {
				if isActiveMRState(mr.State) {
					active = append(active, mr)
				}
			}
			for _, mr := range active {
				if !SameProject(mr, projectID) || mr.IID == carrier.MRIID {
					return nil, &ViolationError{Msg: fmt.Sprintf("%s: Unit MR must belong to this project and differ from the root MR", unit.Identity)}
				}
			}
			candOrder := make([]int, 0, len(active))
			candMap := make(map[int]MergeRequest, len(active))
			for _, mr := range active {
				if _, exists := candMap[mr.IID]; !exists {
					candOrder = append(candOrder, mr.IID)
				}
				candMap[mr.IID] = mr
			}
			overlapTracked := false
			for _, id := range candOrder {
				if _, ok := tracked[id]; ok {
					overlapTracked = true
					break
				}
			}
			if len(candMap) > 1 || overlapTracked {
				return nil, &ViolationError{Msg: fmt.Sprintf("%s: expected one distinct MR for this Unit", unit.Identity)}
			}
			for _, id := range candOrder {
				tracked[id] = struct{}{}
			}
			if unit.MRIID == 0 && len(candOrder) > 0 {
				detail, err := client.MergeRequest(candOrder[0])
				if err != nil {
					return nil, err
				}
				if !SameProject(detail, projectID) {
					return nil, &ViolationError{Msg: fmt.Sprintf("%s: tracked MR no longer belongs to this project", unit.Identity)}
				}
				mrs = []MergeRequest{detail}
			} else {
				mrs = make([]MergeRequest, 0, len(candOrder))
				for _, id := range candOrder {
					mrs = append(mrs, candMap[id])
				}
			}
		}

		state, reason, mergeSHA := "candidate", "no live blocker", ""
		var branches map[string]struct{}
		expectedTarget := targetBranchName(unit.Target)
		if expectedTarget == "" {
			expectedTarget = target
		}
		source, head, mergedAt, targetBase := "", "", "", ""

		for _, mr := range mrs {
			if !isActiveMRState(mr.State) {
				continue
			}
			actualTarget := mr.TargetBranch
			source = mr.SourceBranch
			head = mr.SHA
			if actualTarget != expectedTarget && (carrier != nil || mr.State == "merged") {
				state = "blocked"
				reason = fmt.Sprintf("MR !%d %s %s", mr.IID, MergedWrongTarget, expectedTarget)
				continue
			}
			if mr.State != "merged" {
				if state == "candidate" {
					state = "review"
					reason = fmt.Sprintf("MR !%d open", mr.IID)
				}
				continue
			}
			var sha string
			if carrier != nil {
				var err error
				sha, err = PreservedMerge(client, mr)
				if err != nil {
					return nil, err
				}
			} else {
				sha = mr.MergeCommitSHA
				if sha == "" {
					sha = mr.SquashCommitSHA
				}
			}
			if sha == "" {
				state, reason = "blocked", MergedMissingEvidence
			} else {
				mergedAt = mr.MergedAt
				if mr.DiffRefs != nil {
					targetBase = mr.DiffRefs.StartSHA
				} else {
					targetBase = ""
				}
				var err error
				branches, err = client.CommitBranches(sha)
				if err != nil {
					return nil, err
				}
				state = "done"
				reason = fmt.Sprintf("MR !%d merged into %s", mr.IID, actualTarget)
				mergeSHA = sha
				if carrier == nil {
					if _, onTarget := branches[expectedTarget]; !onTarget {
						state, reason = "blocked", MergedUnreachable
						continue
					}
				}
				break
			}
		}

		if state == "candidate" {
			if hasAnyLabel(labels, statusLabels["blocked"]) {
				state, reason = "blocked", "issue has a configured blocked status label"
			} else if unit.ChildIID != 0 && issue.State == "closed" {
				state, reason = "blocked", "child closed without merged MR"
			} else if (carrier == nil || unit.ChildIID != 0) && hasAnyLabel(labels, statusLabels["running"]) {
				state, reason = "running", "issue active"
			}
		}

		if _, exists := base[unit.Identity]; !exists {
			order = append(order, unit.Identity)
		}
		base[unit.Identity] = UnitState{
			Unit:       unit,
			State:      state,
			Reason:     reason,
			MergeSHA:   mergeSHA,
			Branches:   branches,
			Target:     expectedTarget,
			Source:     source,
			Head:       head,
			MergedAt:   mergedAt,
			TargetBase: targetBase,
		}
	}

	if carrier != nil {
		return treeStates(client, *carrier, rootMR, order, base)
	}

	out := make([]UnitState, 0, len(order))
	for _, id := range order {
		cur := base[id]
		if cur.State == "candidate" {
			waiting := false
			for _, dep := range cur.Unit.Dependencies {
				if base[dep].State != "done" {
					waiting = true
					break
				}
			}
			if waiting {
				out = append(out, UnitState{Unit: cur.Unit, State: "waiting", Reason: "dependencies not done"})
			} else {
				out = append(out, UnitState{Unit: cur.Unit, State: "runnable", Reason: "dependencies done and no live blocker"})
			}
		} else {
			out = append(out, cur)
		}
	}
	return out, nil
}

func treeStates(client Client, carrier Carrier, rootMR *MergeRequest, order []string, states map[string]UnitState) ([]UnitState, error) {
	rootHead := ""
	if rootMR != nil && rootMR.State == "merged" {
		rootHead = rootMR.SHA
	}
	parents := make(map[string]UnitState)
	sourceCount := 0
	for _, id := range order {
		st := states[id]
		if st.Source != "" {
			sourceCount++
			parents[st.Source] = st
		}
	}
	if len(parents) != sourceCount {
		return nil, &ViolationError{Msg: "Unit MR sources must be distinct from each other and the integration branch"}
	}
	if _, clashes := parents[carrier.Branch]; clashes {
		return nil, &ViolationError{Msg: "Unit MR sources must be distinct from each other and the integration branch"}
	}

	prereqs := make(map[string][]string, len(order))
	prereqSet := make(map[string]map[string]struct{}, len(order))
	addPrereq := func(node, dep string) {
		if prereqSet[node] == nil {
			prereqSet[node] = make(map[string]struct{})
		}
		if _, ok := prereqSet[node][dep]; !ok {
			prereqSet[node][dep] = struct{}{}
			prereqs[node] = append(prereqs[node], dep)
		}
	}
	for _, id := range order {
		st := states[id]
		for _, dep := range st.Unit.Dependencies {
			addPrereq(id, dep)
		}
	}
	for _, id := range order {
		st := states[id]
		if parent, ok := parents[st.Target]; ok {
			addPrereq(parent.Unit.Identity, id)
		}
	}
	if cycle := findTopoCycle(order, prereqs); len(cycle) > 0 {
		return nil, &ViolationError{Msg: fmt.Sprintf("MR tree integration and implementation dependency cycle: %s", pyStringList(cycle))}
	}

	reachable := func(st UnitState) (bool, error) {
		parent := st
		seen := make(map[string]struct{})
		for parent.MergeSHA != "" {
			if _, ok := seen[parent.Target]; ok {
				break
			}
			if _, ok := parent.Branches[parent.Target]; ok {
				return true, nil
			}
			if _, ok := parent.Branches[carrier.Branch]; ok {
				return true, nil
			}
			if rootHead != "" {
				ok, err := client.IsAncestor(parent.MergeSHA, rootHead)
				if err != nil {
					return false, err
				}
				if ok {
					return true, nil
				}
			}
			seen[parent.Target] = struct{}{}
			successor, ok := parents[parent.Target]
			if !ok || successor.MergeSHA == "" {
				break
			}
			anc, err := client.IsAncestor(parent.MergeSHA, successor.MergeSHA)
			if err != nil {
				return false, err
			}
			if !anc {
				break
			}
			parent = successor
		}
		return false, nil
	}

	resolved := make(map[string]UnitState, len(order))
	var resolve func(identity string) (UnitState, error)
	resolve = func(identity string) (UnitState, error) {
		if st, ok := resolved[identity]; ok {
			return st, nil
		}
		st := states[identity]
		result := st
		if st.State == "candidate" || st.State == "review" || st.State == "done" {
			var missing []string
			for _, dep := range st.Unit.Dependencies {
				prior, err := resolve(dep)
				if err != nil {
					return UnitState{}, err
				}
				avail, err := DependencyAvailable(client, prior, st)
				if err != nil {
					return UnitState{}, err
				}
				if !avail {
					missing = append(missing, dep)
				}
			}
			if len(missing) > 0 {
				status := "waiting"
				if st.State == "done" {
					status = "blocked"
				}
				reason := "dependencies not available on target: " + strings.Join(missing, ", ")
				if status == "blocked" {
					reason = MergedMissingEvidence + ": " + reason
				}
				result = UnitState{Unit: st.Unit, State: status, Reason: reason}
			} else if st.State == "done" {
				ok, err := reachable(st)
				if err != nil {
					return UnitState{}, err
				}
				if !ok {
					result = UnitState{Unit: st.Unit, State: "blocked", Reason: MergedUnreachable}
				}
			} else if st.State == "candidate" {
				result = UnitState{Unit: st.Unit, State: "runnable", Reason: "dependencies available and no live blocker"}
			}
		}
		resolved[identity] = result
		return result, nil
	}

	out := make([]UnitState, 0, len(order))
	for _, id := range order {
		st, err := resolve(id)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

func DependencyAvailable(client Client, prior, consumer UnitState) (bool, error) {
	if prior.State != "done" {
		return false, nil
	}
	if consumer.MergeSHA == "" {
		if _, ok := prior.Branches[consumer.Target]; !ok {
			return false, nil
		}
		if consumer.State == "candidate" {
			return true, nil
		}
		if consumer.Head == "" {
			return false, nil
		}
		return client.IsAncestor(prior.MergeSHA, consumer.Head)
	}
	if prior.MergedAt == "" || consumer.MergedAt == "" {
		return false, nil
	}
	priorAt, err := parseISO8601(prior.MergedAt)
	if err != nil {
		return false, &ViolationError{Msg: err.Error()}
	}
	consumerAt, err := parseISO8601(consumer.MergedAt)
	if err != nil {
		return false, &ViolationError{Msg: err.Error()}
	}
	if !priorAt.Before(consumerAt) {
		return false, nil
	}
	ancHead, err := client.IsAncestor(prior.MergeSHA, consumer.Head)
	if err != nil {
		return false, err
	}
	if !ancHead {
		return false, nil
	}
	if consumer.MergeSHA == consumer.Head && prior.Target == consumer.Target {
		return true, nil
	}
	prevTarget := consumer.TargetBase
	if consumer.MergeSHA != consumer.Head {
		prevTarget, err = client.FirstParent(consumer.MergeSHA)
		if err != nil {
			return false, err
		}
	}
	if prevTarget == "" {
		return false, nil
	}
	return client.IsAncestor(prior.MergeSHA, prevTarget)
}

func CarrierState(client Client, carrier Carrier, mr *MergeRequest, states []UnitState, defaultBranch string) (string, string, error) {
	if mr != nil && (mr.SourceBranch != carrier.Branch || mr.TargetBranch != defaultBranch) {
		return "blocked", fmt.Sprintf("root MR must target %s from %s", defaultBranch, carrier.Branch), nil
	}
	var pendingIDs []string
	for _, st := range states {
		if st.State != "done" {
			pendingIDs = append(pendingIDs, st.Unit.Identity)
		}
	}
	pending := strings.Join(pendingIDs, ", ")

	mrState := ""
	if mr != nil {
		mrState = mr.State
	}

	if mrState == "merged" {
		if pending != "" {
			return "blocked", fmt.Sprintf("root MR merged before integration: %s", pending), nil
		}
		landed, err := PreservedMerge(client, *mr)
		if err != nil {
			return "", "", err
		}
		head := mr.SHA
		if landed == "" {
			return "blocked", "root MR missing ancestry-preserving default-branch merge evidence", nil
		}
		branches, err := client.CommitBranches(landed)
		if err != nil {
			return "", "", err
		}
		if _, ok := branches[defaultBranch]; !ok {
			return "blocked", "root MR missing ancestry-preserving default-branch merge evidence", nil
		}
		var missing []string
		for _, st := range states {
			anc, err := client.IsAncestor(st.MergeSHA, head)
			if err != nil {
				return "", "", err
			}
			if !anc {
				missing = append(missing, st.Unit.Identity)
			}
		}
		if len(missing) > 0 {
			return "blocked", "root MR source did not contain: " + strings.Join(missing, ", "), nil
		}
		return "delivered", fmt.Sprintf("root MR !%d merged into %s", carrier.MRIID, defaultBranch), nil
	}
	if mrState == "locked" {
		return "waiting", fmt.Sprintf("root MR !%d is locked", carrier.MRIID), nil
	}
	if carrier.MRIID != 0 && mrState != "opened" {
		return "blocked", fmt.Sprintf("root MR !%d is not open; reconcile the existing MR", carrier.MRIID), nil
	}
	if pending != "" {
		return "waiting", fmt.Sprintf("awaiting integration: %s", pending), nil
	}
	if mrState == "opened" {
		head := mr.SHA
		if head == "" {
			return "waiting", "root MR source does not yet include every Unit", nil
		}
		for _, st := range states {
			anc, err := client.IsAncestor(st.MergeSHA, head)
			if err != nil {
				return "", "", err
			}
			if !anc {
				return "waiting", "root MR source does not yet include every Unit", nil
			}
		}
		return "review", fmt.Sprintf("root MR !%d open", carrier.MRIID), nil
	}
	for _, st := range states {
		if _, ok := st.Branches[carrier.Branch]; !ok {
			return "waiting", "integration branch does not yet include every Unit", nil
		}
	}
	return "runnable", "all Units integrated; open the root MR", nil
}

type UnitReport struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type CarrierReport struct {
	Branch string `json:"branch,omitempty"`
	MRIID  int    `json:"mr_iid,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type FrontierResult struct {
	Mode       string
	ExitCode   int
	UnitCount  int
	Violations []string
	Deferred   map[string][]string
	Units      []UnitReport
	Runnable   []string
	Carrier    *CarrierReport
	Lines      []string
}

type FrontierOptions struct {
	GitLabIssueStatusLabels map[string][]string
}

func Evaluate(root, description string, live bool, client Client, planIssue Issue, opts FrontierOptions) (FrontierResult, error) {
	res := FrontierResult{
		Mode:     "draft",
		Deferred: map[string][]string{},
		Units:    []UnitReport{},
		Runnable: []string{},
	}
	if live {
		res.Mode = "plan"
	}

	errs, units, err := CheckDraftStructure(root, description)
	if err != nil {
		return res, err
	}
	res.UnitCount = len(units)

	var target string
	var carrier *Carrier
	target, targetErr := DeclaredDeliveryTarget(description)
	if targetErr != nil {
		errs = append(errs, targetErr.Error())
	} else {
		var carrierErr error
		carrier, carrierErr = ParseCarrier(description, target, units)
		if carrierErr != nil {
			errs = append(errs, carrierErr.Error())
		}
	}

	if len(errs) > 0 {
		for _, e := range errs {
			res.Lines = append(res.Lines, "VIOLATION: "+e)
		}
		res.Lines = append(res.Lines, fmt.Sprintf("plan-frontier: FAIL (%d violation(s))", len(errs)))
		res.Violations = errs
		res.ExitCode = 1
		return res, nil
	}

	deferred, err := DeferredChecks(root, units)
	if err != nil {
		return res, err
	}
	slugs := make([]string, 0, len(deferred))
	for slug := range deferred {
		slugs = append(slugs, slug)
	}
	slices.Sort(slugs)
	for _, slug := range slugs {
		checks := deferred[slug]
		if len(checks) > 0 {
			res.Deferred[slug] = checks
			res.Lines = append(res.Lines, fmt.Sprintf("DEFERRED: %s: ledger - claimed: %s", slug, strings.Join(checks, ", ")))
		}
	}

	if !live {
		res.Lines = append(res.Lines, fmt.Sprintf("plan-frontier: DRAFT STRUCTURE OK (%d Unit(s))", len(units)))
		res.ExitCode = 0
		return res, nil
	}

	project, err := client.ProjectInfo()
	if err != nil {
		return res, err
	}
	defaultBranch := project.DefaultBranch
	if carrier != nil && (target == defaultBranch || anyUnitTargetsBranch(units, defaultBranch)) {
		msg := "only the root MR may target the default branch in an MR tree"
		res.Lines = append(res.Lines, "VIOLATION: "+msg)
		res.Violations = []string{msg}
		res.ExitCode = 1
		return res, nil
	}

	var rootMR *MergeRequest
	discoveredRoot := false
	if carrier != nil && carrier.MRIID != 0 {
		mr, err := client.MergeRequest(carrier.MRIID)
		if err != nil {
			return res, err
		}
		rootMR = &mr
	} else if carrier != nil {
		candidates, err := client.FindRootMRs(carrier.Branch, defaultBranch, project.ID)
		if err != nil {
			return res, err
		}
		if len(candidates) > 1 {
			reason := "multiple root MRs match the integration branch"
			res.Lines = append(res.Lines, "CARRIER\tblocked\t"+reason)
			res.Carrier = &CarrierReport{Branch: carrier.Branch, State: "blocked", Reason: reason}
			res.Violations = []string{"CARRIER: " + reason}
			res.ExitCode = 1
			return res, nil
		}
		if len(candidates) == 1 {
			carrier = &Carrier{Branch: carrier.Branch, MRIID: candidates[0].IID}
			mr, err := client.MergeRequest(carrier.MRIID)
			if err != nil {
				return res, err
			}
			rootMR = &mr
			discoveredRoot = true
		}
	}

	if rootMR != nil && !SameProject(*rootMR, project.ID) {
		reason := "root MR must belong to the Plan project"
		res.Lines = append(res.Lines, "CARRIER\tblocked\t"+reason)
		branch := ""
		iid := 0
		if carrier != nil {
			branch = carrier.Branch
			iid = carrier.MRIID
		}
		res.Carrier = &CarrierReport{Branch: branch, MRIID: iid, State: "blocked", Reason: reason}
		res.Violations = []string{"CARRIER: " + reason}
		res.ExitCode = 1
		return res, nil
	}

	effectiveTarget := target
	if effectiveTarget == "" {
		effectiveTarget = defaultBranch
	}
	states, err := CurrentStates(client, units, effectiveTarget, carrier, rootMR, project.ID, planIssue, opts.GitLabIssueStatusLabels)
	if err != nil {
		var verr *ViolationError
		if errors.As(err, &verr) {
			res.Lines = append(res.Lines, "VIOLATION: "+verr.Error())
			res.Violations = []string{verr.Error()}
			res.ExitCode = 1
			return res, nil
		}
		return res, err
	}

	invalidMerged := false
	for _, st := range states {
		res.Lines = append(res.Lines, fmt.Sprintf("%s\t%s\t%s", st.Unit.Identity, st.State, st.Reason))
		res.Units = append(res.Units, UnitReport{ID: st.Unit.Identity, State: st.State, Reason: st.Reason})
		if st.State == "runnable" {
			res.Runnable = append(res.Runnable, st.Unit.Identity)
		}
		if IsInvalidMergedReason(st.Reason) {
			invalidMerged = true
			res.Violations = append(res.Violations, fmt.Sprintf("%s: %s", st.Unit.Identity, st.Reason))
		}
	}
	runnableLine := "none"
	if len(res.Runnable) > 0 {
		runnableLine = strings.Join(res.Runnable, ", ")
	}
	res.Lines = append(res.Lines, "plan-frontier: RUNNABLE "+runnableLine)

	if carrier != nil {
		cState, cReason, err := CarrierState(client, *carrier, rootMR, states, defaultBranch)
		if err != nil {
			return res, err
		}
		if discoveredRoot {
			reason := fmt.Sprintf("reconcile Root MR: !%d before proceeding (%s)", carrier.MRIID, cState)
			res.Lines = append(res.Lines, "CARRIER\tblocked\t"+reason)
			res.Carrier = &CarrierReport{Branch: carrier.Branch, MRIID: carrier.MRIID, State: "blocked", Reason: reason}
			res.Violations = append(res.Violations, "CARRIER: "+reason)
			res.ExitCode = 1
			return res, nil
		}
		res.Lines = append(res.Lines, fmt.Sprintf("CARRIER\t%s\t%s", cState, cReason))
		res.Carrier = &CarrierReport{Branch: carrier.Branch, MRIID: carrier.MRIID, State: cState, Reason: cReason}
		if cState == "blocked" {
			res.Violations = append(res.Violations, "CARRIER: "+cReason)
			res.ExitCode = 1
			return res, nil
		}
	}

	if invalidMerged {
		res.ExitCode = 1
	}
	return res, nil
}

func targetBranchName(target string) string {
	branch, _, _ := strings.Cut(target, "@")
	return branch
}

func anyUnitTargetsBranch(units []Unit, branch string) bool {
	for _, u := range units {
		if targetBranchName(u.Target) == branch {
			return true
		}
	}
	return false
}

func hasAnyLabel(labels map[string]struct{}, names []string) bool {
	for _, name := range names {
		if _, ok := labels[name]; ok {
			return true
		}
	}
	return false
}

func findTopoCycle(order []string, prereqs map[string][]string) []string {
	allNodes := append([]string(nil), order...)
	seenNode := make(map[string]struct{}, len(order))
	for _, n := range order {
		seenNode[n] = struct{}{}
	}
	for _, n := range order {
		for _, p := range prereqs[n] {
			if _, ok := seenNode[p]; !ok {
				seenNode[p] = struct{}{}
				allNodes = append(allNodes, p)
			}
		}
	}

	inDeg := make(map[string]int, len(allNodes))
	succs := make(map[string][]string, len(allNodes))
	for _, n := range allNodes {
		inDeg[n] = len(prereqs[n])
		for _, p := range prereqs[n] {
			succs[p] = append(succs[p], n)
		}
	}

	var ready []string
	for _, n := range allNodes {
		if inDeg[n] == 0 {
			ready = append(ready, n)
		}
	}
	emitted := 0
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		emitted++
		for _, s := range succs[cur] {
			inDeg[s]--
			if inDeg[s] == 0 {
				ready = append(ready, s)
			}
		}
	}
	if emitted == len(allNodes) {
		return nil
	}

	visited := make(map[string]bool, len(allNodes))
	for _, start := range allNodes {
		if inDeg[start] == 0 || visited[start] {
			continue
		}
		var stack []string
		pos := make(map[string]int)
		var dfs func(node string) []string
		dfs = func(node string) []string {
			visited[node] = true
			pos[node] = len(stack)
			stack = append(stack, node)
			for _, next := range succs[node] {
				if inDeg[next] == 0 {
					continue
				}
				if idx, onStack := pos[next]; onStack {
					cycle := make([]string, 0, len(stack)-idx+1)
					cycle = append(cycle, stack[idx:]...)
					cycle = append(cycle, next)
					return cycle
				}
				if !visited[next] {
					if cycle := dfs(next); len(cycle) > 0 {
						return cycle
					}
				}
			}
			delete(pos, node)
			stack = stack[:len(stack)-1]
			return nil
		}
		if cycle := dfs(start); len(cycle) > 0 {
			return cycle
		}
	}
	return nil
}

func parseISO8601(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05.999999999",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("Invalid isoformat string: %s", pyQuote(s))
}

func pyURLQuote(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '_' || c == '.' || c == '-' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
