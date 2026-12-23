package engine

func IndexReady(generation int) bool { return generation != 0 }

func CommitSnapshot(generation int) bool { return IndexReady(generation) }
