package plugins

// CardApplyRequest asks to make one checked draft revision live.
type CardApplyRequest struct {
	RequestID     string
	ID            string
	Draft         int64
	Digest        string
	BaseSelection uint64
	// AutoApply is set only by the checked create/check handler. Manual Apply is
	// reserved for drafts explicitly saved with draftOnly.
	AutoApply bool
}

//nolint:cyclop // Selection checks reuse, conflict, and live-limit invariants before mutating entries.
func cardApplySelection(
	record *cardRecord, req CardApplyRequest,
) (index int, reuseDifferentCard, appendEntry bool, err error) {
	index = cardApplyEntryIndex(record, req)
	if index < 0 {
		if req.BaseSelection != 0 {
			return -1, false, false, cardBusy(record, "the card has changed; list and retry")
		}
		if countLiveOrWaiting(record.entries) >= cardMaxPages {
			return -1, false, false, cardPageLimitError()
		}
		if countHomeLiveOrWaiting(record.entries) >= cardMaxLive {
			return -1, false, false, cardLimitError()
		}
		return -1, false, true, nil
	}

	entry := record.entries[index]
	if entryEmpty(entry) {
		if req.BaseSelection != entry.Revision &&
			(req.BaseSelection != 0 || (entry.ID == req.ID && req.AutoApply)) {
			return -1, false, false, cardBusyEntry(entry, "the card has changed; list and retry")
		}
		reuseDifferentCard = entry.ID != req.ID
	} else if entry.Revision != req.BaseSelection {
		return -1, false, false, cardBusyEntry(entry, "the card has changed; list and retry")
	}
	if entry.Current == nil {
		if countLiveOrWaiting(record.entries) >= cardMaxPages {
			return -1, false, false, cardPageLimitError()
		}
		if (!entry.HomeHidden || !entry.Page) && countHomeLiveOrWaiting(record.entries) >= cardMaxLive {
			return -1, false, false, cardLimitError()
		}
	}
	return index, reuseDifferentCard, false, nil
}

func cardApplyEntryIndex(record *cardRecord, req CardApplyRequest) int {
	index := record.findEntryByID(req.ID)
	if index < 0 && !req.AutoApply && req.BaseSelection != 0 && len(record.entries) == 1 {
		only := record.entries[0]
		if entryEmpty(only) && only.Revision == req.BaseSelection {
			return 0
		}
	}
	return index
}
