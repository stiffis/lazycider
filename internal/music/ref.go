package music

type Kind uint8

const (
	KindUnknown Kind = iota
	KindSong
	KindAlbum
	KindArtist
	KindPlaylist
	KindStation
	KindVideo
)

type Origin uint8

const (
	OriginCatalog Origin = iota
	OriginLibrary
	OriginLocal
)

type ItemRef struct {
	Kind   Kind
	Origin Origin
	ID     string
}

func (r ItemRef) IsZero() bool { return r == ItemRef{} }

type ArtOrigin uint8

const (
	ArtBackend ArtOrigin = iota
	ArtUntrusted
	ArtFile
)

type ArtworkRef struct {
	URL      string
	Template string
	Key      string
	Origin   ArtOrigin
	Backend  string
}
