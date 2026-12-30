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

// IsPartial reports whether a known sum omits something.
func (s Sum) IsPartial() bool { return s.Known && (s.Partial || s.Missing) }

// Usage accumulates accepted usage contributions.
type Usage struct {
	Tokens       Tokens
	CostSum      int64
	Events       int
	Tokenless    int
	Costless     int
	TokenPartial bool
	CostPartial  bool
	Unpriced     int
	Estimated    int
	CostSources  map[string]int
	// ModelCost splits CostSum by model.
	ModelCost map[string]int64
}

func (u *Usage) addEvent(e Event) {
	u.Tokens.add(e.Tokens)
	u.CostSum += e.Cost
	u.Events++
	if e.TokensAbsent {
		u.Tokenless++
	}
	u.TokenPartial = u.TokenPartial || e.TokensPartial
	if e.CostAbsent {
		u.Costless++
		return
	}
	u.CostPartial = u.CostPartial || e.CostPartial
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
	u.Tokenless += o.Tokenless
	u.Costless += o.Costless
	u.TokenPartial = u.TokenPartial || o.TokenPartial
	u.CostPartial = u.CostPartial || o.CostPartial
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
// some are. Without contributions there is no recorded cost.
func (u Usage) Cost() Sum {
	if u.Unpriced >= u.Events-u.Costless {
		return Sum{Missing: true}
	}
	return Sum{Value: u.CostSum, Known: true, Partial: u.Unpriced > 0 || u.CostPartial}
}

// HasTokens reports whether a contributing observation includes token evidence.
func (u Usage) HasTokens() bool { return u.Events > u.Tokenless }

// Measure is one row or visit's measurements.
type Measure struct {
	// AgentTime is the milliseconds in which at least one agent ran.
	AgentTime Sum
	Usage     Usage
	Turns     int
	// UnpricedTurns counts turns with an unpriced contribution.
	UnpricedTurns int
	// CoveredTurns counts turns with usage, a price and known timing.
	CoveredTurns int
}

// Add folds another measure into m.
func (m *Measure) Add(o Measure) {
	m.AgentTime.Add(o.AgentTime)
	m.Usage.Add(o.Usage)
	m.Turns += o.Turns
	m.UnpricedTurns += o.UnpricedTurns
	m.CoveredTurns += o.CoveredTurns
}

func hasWork(m Measure) bool {
	return m.Turns > 0 || m.Usage.Events > 0 || m.AgentTime.Value > 0
}
