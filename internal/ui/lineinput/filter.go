package lineinput

func NewFilteredHistory(n int, reject func(string) bool) *History {
	h := NewHistory(n)
	h.reject = reject
	return h
}
