package music

type PageToken string

type TrackPage struct {
	Tracks []Track
	Next   PageToken
	Total  int
}

type ItemPage struct {
	Items []Item
	Next  PageToken
	Total int
}
