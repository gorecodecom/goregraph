package service

func AcceptDraft(text string) bool { return text != "" }

func CurrentEpoch() int { return 7 }

func MayRemove(owner bool) bool { return owner }

func BatchAllowed(count int) bool { return count <= 50 }
