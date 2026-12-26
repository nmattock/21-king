package strategy

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"21-king/internal/cards"
	"21-king/internal/rules"
)

const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

// Meta is durable job progress (rewritten after every unit of work).
type Meta struct {
	RulesName   string           `json:"rules_name"`
	Rules       rules.TableRules `json:"rules"`
	Status      string           `json:"status"`
	Phase       string           `json:"phase"` // chart | edge | done
	Done        int              `json:"done"`
	Total       int              `json:"total"`
	ChartDone   int              `json:"chart_done"`
	ChartTotal  int              `json:"chart_total"`
	EdgeIndex   int              `json:"edge_index"`
	EdgeTotal   int              `json:"edge_total"`
	HouseEdge   float64          `json:"house_edge,omitempty"`
	PlayerEdge  float64          `json:"player_edge,omitempty"`
	Error       string           `json:"error,omitempty"`
	UpdatedAt   time.Time        `json:"updated_at"`
	StartedAt   time.Time        `json:"started_at"`
	CompletedAt *time.Time       `json:"completed_at,omitempty"`
}

// edgeProgress checkpoints the house-edge running sum.
type edgeProgress struct {
	Index        int    `json:"index"`
	TotalWaysNum string `json:"total_ways_num"`
	TotalWaysDen string `json:"total_ways_den"`
	WeightedNum  string `json:"weighted_num"`
	WeightedDen  string `json:"weighted_den"`
}

type chartTask struct {
	Kind  string // hard|soft|pairs
	Label string
	Cards []int
	Up    int
}

type edgeTask struct {
	C1, C2, Up int
	Ways1      int // multiplicity of c1 in full shoe
	Ways2      int // of c2 after removing c1
	WaysUp     int // of up after removing c1,c2
}

// Job is a sequential, resumable strategy build rooted at a directory.
type Job struct {
	Dir  string
	Meta Meta

	chartTasks []chartTask
	edgeTasks  []edgeTask
}

// DefaultJobsRoot is where on-disk jobs live.
func DefaultJobsRoot() string {
	return filepath.Join("data", "strategy", "jobs")
}

// JobDir returns the directory for a named ruleset job.
func JobDir(root, name string) string {
	return filepath.Join(root, name)
}

// OpenOrCreate prepares a job directory and work lists (does not compute).
func OpenOrCreate(root string, r rules.TableRules) (*Job, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	dir := JobDir(root, r.Name)
	if err := os.MkdirAll(filepath.Join(dir, "cache"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "chart", "hard"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "chart", "soft"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "chart", "pairs"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "edge"), 0o755); err != nil {
		return nil, err
	}

	j := &Job{Dir: dir}
	j.chartTasks = buildChartTasks()
	j.edgeTasks = buildEdgeTasks(r.Decks)
	j.Meta = Meta{
		RulesName:  r.Name,
		Rules:      r,
		Status:     StatusPending,
		Phase:      "chart",
		ChartTotal: len(j.chartTasks),
		EdgeTotal:  len(j.edgeTasks),
		Total:      len(j.chartTasks) + len(j.edgeTasks),
		StartedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	if existing, err := ReadMeta(dir); err == nil {
		if rules.EqualSettings(existing.Rules, r) {
			j.Meta.Status = existing.Status
			j.Meta.Phase = existing.Phase
			j.Meta.Done = existing.Done
			j.Meta.ChartDone = existing.ChartDone
			j.Meta.EdgeIndex = existing.EdgeIndex
			j.Meta.HouseEdge = existing.HouseEdge
			j.Meta.PlayerEdge = existing.PlayerEdge
			j.Meta.Error = existing.Error
			j.Meta.StartedAt = existing.StartedAt
			j.Meta.CompletedAt = existing.CompletedAt
			if j.Meta.StartedAt.IsZero() {
				j.Meta.StartedAt = time.Now().UTC()
			}
			j.Meta.Rules = existing.Rules
			j.Meta.Rules.Name = r.Name
		} else if err := resetJobProgress(dir); err != nil {
			return nil, err
		}
	}
	return j, j.saveMeta()
}

// resetJobProgress clears checkpoints when table settings change.
func resetJobProgress(dir string) error {
	for _, sub := range []string{"cache", "chart", "edge"} {
		p := filepath.Join(dir, sub)
		entries, err := os.ReadDir(p)
		if err != nil {
			continue
		}
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(p, e.Name()))
		}
	}
	// Recreate chart subdirs — RemoveAll deletes hard/soft/pairs folders.
	for _, sub := range []string{
		filepath.Join(dir, "cache"),
		filepath.Join(dir, "chart", "hard"),
		filepath.Join(dir, "chart", "soft"),
		filepath.Join(dir, "chart", "pairs"),
		filepath.Join(dir, "edge"),
	} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// ListJobNames scans the jobs root for in-progress or completed job folders.
func ListJobNames(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// ReadMeta loads job metadata from disk.
func ReadMeta(dir string) (Meta, error) {
	var m Meta
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(raw, &m)
	return m, err
}

func (j *Job) metaPath() string { return filepath.Join(j.Dir, "meta.json") }

func (j *Job) saveMeta() error {
	j.Meta.UpdatedAt = time.Now().UTC()
	j.Meta.Done = j.Meta.ChartDone + j.Meta.EdgeIndex
	j.Meta.Total = j.Meta.ChartTotal + j.Meta.EdgeTotal
	return writeJSONAtomic(j.metaPath(), j.Meta)
}

func (j *Job) cachePath(hk string) string {
	return filepath.Join(j.Dir, "cache", hk+".json")
}

func (j *Job) chartCellPath(kind, label string, up int) string {
	safe := sanitizeLabel(label)
	return filepath.Join(j.Dir, "chart", kind, fmt.Sprintf("%s__%d.json", safe, up))
}

func (j *Job) edgeProgressPath() string {
	return filepath.Join(j.Dir, "edge", "progress.json")
}

func (j *Job) finalChartPath() string {
	return filepath.Join(j.Dir, "chart.json")
}

// PublishedChartPath is the embeddable / served final chart location.
func PublishedChartPath(name string) string {
	return filepath.Join("data", "strategy", name+".json")
}

func sanitizeLabel(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b = append(b, c)
		default:
			b = append(b, '_')
		}
	}
	return string(b)
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func buildChartTasks() []chartTask {
	var tasks []chartTask
	for _, up := range upcards() {
		for _, label := range hardRows() {
			var total int
			fmt.Sscanf(label, "%d", &total)
			tasks = append(tasks, chartTask{Kind: "hard", Label: label, Cards: hardCards(total), Up: up})
		}
		for _, label := range softRows() {
			tasks = append(tasks, chartTask{Kind: "soft", Label: label, Cards: softCards(label), Up: up})
		}
		for _, label := range pairRows() {
			tasks = append(tasks, chartTask{Kind: "pairs", Label: label, Cards: pairCards(label), Up: up})
		}
	}
	return tasks
}

func buildEdgeTasks(decks int) []edgeTask {
	shoe := cards.NewShoe(decks)
	var tasks []edgeTask
	for c1 := cards.Ace; c1 <= cards.Ten; c1++ {
		n1 := shoe[c1]
		if n1 <= 0 {
			continue
		}
		shoe1 := shoe.Remove(c1)
		for c2 := cards.Ace; c2 <= cards.Ten; c2++ {
			n2 := shoe1[c2]
			if n2 <= 0 {
				continue
			}
			shoe2 := shoe1.Remove(c2)
			for up := cards.Ace; up <= cards.Ten; up++ {
				nUp := shoe2[up]
				if nUp <= 0 {
					continue
				}
				tasks = append(tasks, edgeTask{
					C1: c1, C2: c2, Up: up,
					Ways1: n1, Ways2: n2, WaysUp: nUp,
				})
			}
		}
	}
	return tasks
}

// LoadOrComputeCell returns a cached BestCell, computing and persisting if needed.
func (j *Job) LoadOrComputeCell(cs []int, up int) (Cell, error) {
	hk := handKey(cs, up)
	path := j.cachePath(hk)
	var cell Cell
	if err := readJSON(path, &cell); err == nil {
		return cell, nil
	}
	cell, err := BestCell(j.Meta.Rules, cs, up)
	if err != nil {
		return Cell{}, err
	}
	if err := writeJSONAtomic(path, cell); err != nil {
		return Cell{}, err
	}
	return cell, nil
}

// Run executes remaining work sequentially. Safe to call again after a crash.
func (j *Job) Run(logf func(string, ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if j.Meta.Status == StatusCompleted {
		logf("job %s already completed", j.Meta.RulesName)
		return nil
	}

	j.Meta.Status = StatusRunning
	j.Meta.Error = ""
	if err := j.saveMeta(); err != nil {
		return err
	}

	if err := j.runChartPhase(logf); err != nil {
		return j.fail(err)
	}
	if err := j.runEdgePhase(logf); err != nil {
		return j.fail(err)
	}
	if err := j.finalize(logf); err != nil {
		return j.fail(err)
	}
	return nil
}

func (j *Job) fail(err error) error {
	j.Meta.Status = StatusFailed
	j.Meta.Error = err.Error()
	_ = j.saveMeta()
	return err
}

func (j *Job) runChartPhase(logf func(string, ...any)) error {
	j.Meta.Phase = "chart"
	_ = j.saveMeta()

	for i, t := range j.chartTasks {
		path := j.chartCellPath(t.Kind, t.Label, t.Up)
		if _, err := os.Stat(path); err == nil {
			if i+1 > j.Meta.ChartDone {
				j.Meta.ChartDone = i + 1
			}
			continue
		}

		cell, err := j.LoadOrComputeCell(t.Cards, t.Up)
		if err != nil {
			return fmt.Errorf("chart %s %s vs %d: %w", t.Kind, t.Label, t.Up, err)
		}
		cell.Label = t.Label
		if err := writeJSONAtomic(path, cell); err != nil {
			return err
		}

		j.Meta.ChartDone = i + 1
		if err := j.saveMeta(); err != nil {
			return err
		}
		logf("chart %d/%d %s %s vs %d → %s (%.4f)",
			j.Meta.ChartDone, j.Meta.ChartTotal, t.Kind, t.Label, t.Up, cell.Best, cell.EV)

		// Keep RSS down: one evaluation tree at a time, then GC.
		runtime.GC()
	}
	j.Meta.ChartDone = j.Meta.ChartTotal
	return j.saveMeta()
}

func (j *Job) runEdgePhase(logf func(string, ...any)) error {
	j.Meta.Phase = "edge"
	_ = j.saveMeta()

	totalWays := big.NewRat(0, 1)
	weighted := big.NewRat(0, 1)
	start := 0

	var prog edgeProgress
	if err := readJSON(j.edgeProgressPath(), &prog); err == nil {
		start = prog.Index
		totalWays = ratFrom(prog.TotalWaysNum, prog.TotalWaysDen)
		weighted = ratFrom(prog.WeightedNum, prog.WeightedDen)
		j.Meta.EdgeIndex = start
	}

	for i := start; i < len(j.edgeTasks); i++ {
		t := j.edgeTasks[i]
		cell, err := j.LoadOrComputeCell([]int{t.C1, t.C2}, t.Up)
		if err != nil {
			return fmt.Errorf("edge %d,%d vs %d: %w", t.C1, t.C2, t.Up, err)
		}
		ways := big.NewRat(int64(t.Ways1)*int64(t.Ways2)*int64(t.WaysUp), 1)
		totalWays.Add(totalWays, ways)
		term := new(big.Rat).Mul(ways, new(big.Rat).SetFloat64(cell.EV))
		weighted.Add(weighted, term)

		j.Meta.EdgeIndex = i + 1
		prog = edgeProgress{
			Index:        i + 1,
			TotalWaysNum: totalWays.Num().String(),
			TotalWaysDen: totalWays.Denom().String(),
			WeightedNum:  weighted.Num().String(),
			WeightedDen:  weighted.Denom().String(),
		}
		if err := writeJSONAtomic(j.edgeProgressPath(), prog); err != nil {
			return err
		}
		if err := j.saveMeta(); err != nil {
			return err
		}
		if (i+1)%25 == 0 || i+1 == len(j.edgeTasks) {
			logf("edge %d/%d", i+1, len(j.edgeTasks))
		}
		runtime.GC()
	}

	if totalWays.Sign() == 0 {
		return fmt.Errorf("empty shoe for house edge")
	}
	avg := new(big.Rat).Quo(weighted, totalWays)
	playerEV, _ := avg.Float64()
	j.Meta.HouseEdge = -playerEV
	j.Meta.PlayerEdge = playerEV
	j.Meta.EdgeIndex = j.Meta.EdgeTotal
	return j.saveMeta()
}

func ratFrom(num, den string) *big.Rat {
	r := new(big.Rat)
	if num == "" || den == "" || den == "0" {
		return r
	}
	_, ok := r.SetString(num + "/" + den)
	if !ok {
		return new(big.Rat)
	}
	return r
}

func (j *Job) finalize(logf func(string, ...any)) error {
	chart, err := j.AssembleChart()
	if err != nil {
		return err
	}
	if err := writeJSONAtomic(j.finalChartPath(), chart); err != nil {
		return err
	}
	pub := PublishedChartPath(j.Meta.RulesName)
	if err := os.MkdirAll(filepath.Dir(pub), 0o755); err != nil {
		return err
	}
	if err := writeJSONAtomic(pub, chart); err != nil {
		return err
	}

	now := time.Now().UTC()
	j.Meta.Phase = "done"
	j.Meta.Status = StatusCompleted
	j.Meta.CompletedAt = &now
	j.Meta.Done = j.Meta.Total
	if err := j.saveMeta(); err != nil {
		return err
	}
	logf("completed %s · house edge %.4f%%", j.Meta.RulesName, j.Meta.HouseEdge*100)
	return nil
}

// AssembleChart builds the Chart JSON from per-cell checkpoint files.
func (j *Job) AssembleChart() (Chart, error) {
	hard := Block{Kind: "hard", Rows: hardRows(), Cells: map[string]Cell{}}
	soft := Block{Kind: "soft", Rows: softRows(), Cells: map[string]Cell{}}
	pairs := Block{Kind: "pairs", Rows: pairRows(), Cells: map[string]Cell{}}

	for _, t := range j.chartTasks {
		var cell Cell
		path := j.chartCellPath(t.Kind, t.Label, t.Up)
		if err := readJSON(path, &cell); err != nil {
			return Chart{}, fmt.Errorf("missing cell %s: %w", path, err)
		}
		cell.Label = t.Label
		k := cellKey(t.Label, t.Up)
		switch t.Kind {
		case "hard":
			hard.Cells[k] = cell
		case "soft":
			soft.Cells[k] = cell
		case "pairs":
			pairs.Cells[k] = cell
		}
	}

	return Chart{
		RulesName:  j.Meta.RulesName,
		Rules:      j.Meta.Rules,
		HouseEdge:  j.Meta.HouseEdge,
		PlayerEdge: j.Meta.PlayerEdge,
		Hard:       hard,
		Soft:       soft,
		Pairs:      pairs,
	}, nil
}

// ProgressSnapshot is a JSON-friendly status for the API/UI.
type ProgressSnapshot struct {
	Meta     Meta    `json:"meta"`
	Percent  float64 `json:"percent"`
	HasChart bool    `json:"has_chart"`
}

// Snapshot returns current progress for a job directory.
func Snapshot(dir string) (ProgressSnapshot, error) {
	m, err := ReadMeta(dir)
	if err != nil {
		return ProgressSnapshot{}, err
	}
	pct := 0.0
	if m.Total > 0 {
		pct = 100 * float64(m.Done) / float64(m.Total)
	}
	_, chartErr := os.Stat(filepath.Join(dir, "chart.json"))
	return ProgressSnapshot{
		Meta:     m,
		Percent:  pct,
		HasChart: chartErr == nil && m.Status == StatusCompleted,
	}, nil
}
