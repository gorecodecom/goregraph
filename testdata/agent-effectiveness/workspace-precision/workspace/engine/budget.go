package engine

func MeasureBytes(text string) int { return len(text) }

func FitsBudget(text string) bool { return MeasureBytes(text) <= 8 }
