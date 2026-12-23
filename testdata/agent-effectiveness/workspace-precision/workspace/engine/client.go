package engine

import "example.org/precision/service"

func SaveDraft(text string) bool { return service.AcceptDraft(text) }

func ReadEpoch() int { return service.CurrentEpoch() }

func RemoveDraft(owner bool) bool { return service.MayRemove(owner) }

func SendBatch(count int) bool { return service.BatchAllowed(count) }
