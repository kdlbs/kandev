package stepusage

// Sum adds known values and remembers missing ones. A sum with no known value
// is unknown; a sum that omits a value is partial.
type Sum struct {
	Value   int64
	Known   bool
	Partial bool
	Missing bool
}

func known(v int64) Sum { return Sum{Value: v, Known: true} }

// Add folds another sum into s.
func (s *Sum) Add(o Sum) {
	if !o.Known {
		s.Missing = s.Missing || o.Missing
		return
	}
	s.Value += o.Value
	s.Known = true
	s.Partial = s.Partial || o.Partial
	s.Missing = s.Missing || o.Missing
}

// addUnknown records that a value which should exist is unavailable.
func (s *Sum) addUnknown() { s.Missing = true }

// IsPartial reports whether a known sum omits something.
func (s Sum) IsPartial() bool { return s.Known && (s.Partial || s.Missing) }

// Usage accumulates accepted usage contributions.
type Usage struct {
	Tokens      Tokens
	CostSum     int64
	Events      int
	Unpriced    int
	Estimated   int
	CostSources map[string]int
	// ModelCost splits CostSum by model.
	ModelCost map[string]int64
}

func (u *Usage) addEvent(e Event) {
	u.Tokens.add(e.Tokens)
	u.CostSum += e.Cost
	u.Events++
	if e.CostSource == CostSourceUnpriced {
		u.Unpriced++
	}
	if e.Estimated {
		u.Estimated++
	}
	u.addSource(e.CostSource, 1)
	u.addModel(e.Model, e.Cost)
}

func (u *Usage) addModel(model string, cost int64) {
	if u.ModelCost == nil {
		u.ModelCost = map[string]int64{}
	}
	u.ModelCost[model] += cost
}

func (u *Usage) addSource(source string, count int) {
	if u.CostSources == nil {
		u.CostSources = map[string]int{}
	}
	u.CostSources[source] += count
}

// Add folds another usage accumulator into u.
func (u *Usage) Add(o Usage) {
	u.Tokens.add(o.Tokens)
	u.CostSum += o.CostSum
	u.Events += o.Events
	u.Unpriced += o.Unpriced
	u.Estimated += o.Estimated
	for source, count := range o.CostSources {
		u.addSource(source, count)
	}
	for model, cost := range o.ModelCost {
		u.addModel(model, cost)
	}
}

// Cost is unknown when every contribution is unpriced and partial when only
// some are. No contributions is a measured zero.
func (u Usage) Cost() Sum {
	if u.Events > 0 && u.Unpriced >= u.Events {
		return Sum{Missing: true}
	}
	return Sum{Value: u.CostSum, Known: true, Partial: u.Unpriced > 0}
}

// Measure is one row or visit's measurements. Times are milliseconds.
type Measure struct {
	Elapsed Sum
	Active  Sum
	Agent   Sum
	Waiting Sum
	Usage   Usage
	Turns   int
	// UnpricedTurns counts turns with an unpriced contribution.
	UnpricedTurns int
	// CoveredTurns counts turns with usage, a price and known timing.
	CoveredTurns int
	// ClosingUnknown is set when a closing time needed for elapsed time was
	// never recorded.
	ClosingUnknown bool
}

// Add folds another measure into m.
func (m *Measure) Add(o Measure) {
	m.Elapsed.Add(o.Elapsed)
	m.Active.Add(o.Active)
	m.Agent.Add(o.Agent)
	m.Waiting.Add(o.Waiting)
	m.Usage.Add(o.Usage)
	m.Turns += o.Turns
	m.UnpricedTurns += o.UnpricedTurns
	m.CoveredTurns += o.CoveredTurns
	m.ClosingUnknown = m.ClosingUnknown || o.ClosingUnknown
}
