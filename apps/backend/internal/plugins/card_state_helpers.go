package plugins

func (r *cardRecord) topEntryIndex() int {
	if r.selected >= 0 && r.selected < len(r.entries) && entryListable(r.entries[r.selected]) {
		return r.selected
	}
	for i, entry := range r.entries {
		if entryListable(entry) {
			return i
		}
	}
	for i, entry := range r.entries {
		if !entryLeftover(entry) && entry.Last != nil && entry.Last.Status == CardStatusRemoved {
			return i
		}
	}
	return -1
}

func prepareCardApplyEntry(record *cardRecord, req CardApplyRequest) (int, bool, error) {
	idx := findCardApplyEntry(record, req)
	if idx < 0 {
		if req.BaseSelection != 0 {
			return 0, false, cardBusy(record, "the card has changed; list and retry")
		}
		if countLiveOrWaiting(record.entries) >= cardMaxLive {
			return 0, false, cardLimitError()
		}
		record.entries = append(record.entries, cardEntry{ID: req.ID})
		return len(record.entries) - 1, false, nil
	}
	entry := record.entries[idx]
	reuse, err := validateCardApplyEntry(record, req, entry)
	if err != nil {
		return 0, false, err
	}
	return idx, reuse, nil
}

func findCardApplyEntry(record *cardRecord, req CardApplyRequest) int {
	idx := record.findEntryByID(req.ID)
	if idx < 0 && req.BaseSelection != 0 && len(record.entries) == 1 {
		only := record.entries[0]
		if entryEmpty(only) && only.Revision == req.BaseSelection {
			return 0
		}
	}
	return idx
}

func validateCardApplyEntry(record *cardRecord, req CardApplyRequest, entry cardEntry) (bool, error) {
	if entryEmpty(entry) {
		if req.BaseSelection != 0 && req.BaseSelection != entry.Revision {
			return false, cardBusyEntry(entry, "the card has changed; list and retry")
		}
	} else if entry.Revision != req.BaseSelection {
		return false, cardBusyEntry(entry, "the card has changed; list and retry")
	}
	if entry.Current == nil && countLiveOrWaiting(record.entries) >= cardMaxLive {
		return false, cardLimitError()
	}
	return entryEmpty(entry) && entry.ID != req.ID, nil
}

func (r *cardRecord) rollbackTarget(req CardRollbackRequest) (int, cardEntry, error) {
	if req.ID == "" {
		matches := 0
		for _, candidate := range r.entries {
			if rollbackTargetEntry(candidate, "") {
				matches++
			}
		}
		if matches > 1 {
			return 0, cardEntry{}, draftValidation("card id is required when more than one card matches")
		}
	}
	idx := r.findRollbackEntry(req.ID)
	if idx < 0 {
		return 0, cardEntry{}, ErrDraftNotFound
	}
	entry := r.entries[idx]
	if entry.Revision != req.BaseSelection {
		return 0, cardEntry{}, cardBusyEntry(entry, "the card has changed; list and retry")
	}
	if entry.Pending != nil {
		return 0, cardEntry{}, cardBusyEntry(entry, "another change is waiting; wait for it to finish")
	}
	if !entry.CanUndo {
		return 0, cardEntry{}, cardBusyEntry(entry, "there is nothing to undo")
	}
	return idx, entry, nil
}

func (record *cardRecord) removeTarget(req CardRemoveRequest) (cardRemoveTarget, error) {
	if req.ID == "" {
		matches := 0
		for _, candidate := range record.entries {
			if candidate.Current != nil || candidate.Pending != nil {
				matches++
			}
		}
		if matches > 1 {
			return cardRemoveTarget{}, draftValidation("card id is required when more than one card matches")
		}
	}
	idx := record.findRemoveEntry(req.ID)
	if idx < 0 {
		return cardRemoveTarget{}, ErrDraftNotFound
	}
	entry := record.entries[idx]
	if entry.Revision != req.BaseSelection {
		return cardRemoveTarget{}, cardBusyEntry(entry, "the card has changed; list and retry")
	}
	record.selectEntry(idx)
	target, ok := findCardRemoveTarget(record, req.ID)
	if !ok {
		return cardRemoveTarget{}, ErrDraftNotFound
	}
	return target, nil
}
